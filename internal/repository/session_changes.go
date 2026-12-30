package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (s *gitSession) Stage(ctx context.Context, file File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.mutateIndex(ctx, OperationStage, "Stage "+file.Path, func() error {
		if err := s.git.WorkingTree.StageFiles(stageNames(file), nil); err != nil {
			return fmt.Errorf("stage file: %w", err)
		}
		return nil
	})
}

func (s *gitSession) Unstage(ctx context.Context, file File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.mutateIndex(ctx, OperationUnstage, "Unstage "+file.Path, func() error {
		if err := s.git.WorkingTree.UnStageFile(fileNames(file), file.Tracked); err != nil {
			return fmt.Errorf("unstage file: %w", err)
		}
		return nil
	})
}

// ApplyCachedPatch is retained for callers of the original selected-line
// API. It now crosses the same request/preview/CAS boundary as every other
// patch mutation; new UI code holds its private preview explicitly.
func (s *gitSession) ApplyCachedPatch(ctx context.Context, patchText string, reverse bool) error {
	preview, err := s.PreviewPatchRequest(ctx, PatchRequest{
		Text: patchText, Target: PatchIndex, Reverse: reverse,
	})
	if err != nil {
		return err
	}
	return s.ApplyPatch(ctx, preview)
}

// ApplyWorkingTreePatch is the corresponding compatibility path for ordinary
// worktree patches. Reverse application also keeps the established recovery
// snapshot and restore-work behavior.
func (s *gitSession) ApplyWorkingTreePatch(ctx context.Context, patchText string, reverse bool) error {
	preview, err := s.PreviewPatchRequest(ctx, PatchRequest{
		Text: patchText, Target: PatchWorktree, Reverse: reverse,
	})
	if err != nil {
		return err
	}
	return s.ApplyPatch(ctx, preview)
}

func (s *gitSession) applyWorkingTreePatch(ctx context.Context, patchText string, reverse bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, cleanup, err := s.temporaryFile("lazygitgo-worktree-*.patch", []byte(patchText), 0o600)
	if err != nil {
		return fmt.Errorf("write the patch: %w", err)
	}
	defer cleanup()
	args := []string{"git", "apply", "--recount", "--whitespace=nowarn"}
	if reverse {
		args = append(args, "--reverse")
	}
	for _, extra := range []string{"--check", ""} {
		command := append([]string(nil), args...)
		if extra != "" {
			command = append(command, extra)
		}
		output, err := s.cmd.New(append(command, name)).RunWithOutput()
		if err != nil {
			return fmt.Errorf("apply patch to the working tree: %w: %s", err, strings.TrimSpace(output))
		}
	}
	return nil
}

func (s *gitSession) StageAll(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.mutateIndex(ctx, OperationStage, "Stage all changes", func() error {
		// Staging a conflicted file marks it resolved, markers and all. Stage
		// All leaves those to their own Resolve action: git add -A cannot
		// skip them, so their conflict entries are put back afterwards.
		conflicts, err := s.cmd.New([]string{"git", "ls-files", "--unmerged", "-z"}).RunWithOutput()
		if err != nil {
			return fmt.Errorf("list conflicted files: %w", err)
		}
		added := s.addKeepingGoing("-A")
		if _, partial := AsPartialStage(added); added != nil && !partial {
			return fmt.Errorf("stage all files: %w", added)
		}
		if conflicts != "" {
			var input strings.Builder
			for _, entry := range strings.Split(strings.Trim(conflicts, "\x00"), "\x00") {
				if _, path, ok := strings.Cut(entry, "\t"); ok {
					// A zero entry removes the resolved one; the others bring
					// the three conflict stages back.
					input.WriteString("0 0000000000000000000000000000000000000000\t" + path + "\x00")
				}
			}
			input.WriteString(conflicts)
			if output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).SetStdin(input.String()).RunWithOutput(); err != nil {
				return fmt.Errorf("keep conflicts unresolved: %w: %s", err, strings.TrimSpace(output))
			}
		}
		return added
	})
}

func (s *gitSession) UnstageAll(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.mutateIndex(ctx, OperationUnstage, "Unstage all changes", func() error {
		if err := s.git.WorkingTree.UnstageAll(); err != nil {
			return fmt.Errorf("unstage all files: %w", err)
		}
		return nil
	})
}

func (s *gitSession) StageFiles(ctx context.Context, files []File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	var names []string
	for _, file := range files {
		names = append(names, stageNames(file)...)
	}
	return s.mutateIndex(ctx, OperationStage, fmt.Sprintf("Stage %d files", len(files)), func() error {
		if err := partialStage(s.runWithPaths([]string{"add", "--ignore-errors"}, names)); err != nil {
			return fmt.Errorf("stage files: %w", err)
		}
		return nil
	})
}

func (s *gitSession) UnstageFiles(ctx context.Context, files []File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	// Git unstages a tracked path by resetting it and an added one by
	// removing it from the index, so the two kinds go in separate commands.
	var tracked, added []string
	for _, file := range files {
		if file.Tracked {
			tracked = append(tracked, fileNames(file)...)
		} else {
			added = append(added, fileNames(file)...)
		}
	}
	return s.mutateIndex(ctx, OperationUnstage, fmt.Sprintf("Unstage %d files", len(files)), func() error {
		if len(tracked) > 0 {
			if output, err := s.runWithPaths([]string{"reset", "HEAD"}, tracked); err != nil {
				return fmt.Errorf("unstage files: %w: %s", err, strings.TrimSpace(output))
			}
		}
		if len(added) > 0 {
			if output, err := s.runWithPaths([]string{"rm", "--cached", "--force"}, added); err != nil {
				return fmt.Errorf("unstage files: %w: %s", err, strings.TrimSpace(output))
			}
		}
		return nil
	})
}

func (s *gitSession) Commit(ctx context.Context, summary string, description string, amend bool) error {
	return s.commit(ctx, summary, description, amend, false)
}

// CommitWithoutHooks commits the staged changes the way Commit does but passes
// --no-verify, so the pre-commit and commit-msg hooks do not run. It is only
// ever reached from an action that says so; Commit never skips hooks.
func (s *gitSession) CommitWithoutHooks(ctx context.Context, summary string, description string) error {
	return s.commit(ctx, summary, description, false, true)
}

func (s *gitSession) commit(ctx context.Context, summary string, description string, amend bool, skipHooks bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if summary == "" {
		return fmt.Errorf("commit summary is required")
	}
	if err := s.commitReadiness(amend); err != nil {
		return err
	}
	summaryLabel := "Commit " + strings.TrimSpace(summary)
	if skipHooks {
		summaryLabel = "Commit without hooks " + strings.TrimSpace(summary)
	}
	if amend {
		summaryLabel = "Amend HEAD"
	}
	return s.withWorkspaceMutation(ctx, OperationCommit, summaryLabel, true, func() error {
		if amend {
			if err := s.amendHeadWithMessage(summary, description, false); err != nil {
				return fmt.Errorf("amend commit: %w", s.commitError(err, err.Error()))
			}
			return nil
		}
		// Build the command directly: lazygit's optional SkipHookPrefix must
		// never turn into --no-verify. Once this command begins it is not cancelled.
		args := []string{"git", "commit"}
		if skipHooks {
			args = append(args, "--no-verify")
		}
		args = append(args, "-m", summary)
		if description != "" {
			args = append(args, "-m", description)
		}
		if output, err := s.cmd.New(args).AddEnvVars(GitHookJudgedEnv + "=1").RunWithOutput(); err != nil {
			err = fmt.Errorf("create commit: %w: %s", err, strings.TrimSpace(output))
			if skipHooks {
				return err
			}
			return s.commitError(err, output)
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		// Index commits and amends affect tracked content, not unrelated
		// ignored working-tree files. Preserve the scope on both recovery
		// snapshots as well, without requiring a portable filename for data
		// that this operation never reads or overwrites.
		return s.captureWorkSnapshotWithIgnored(ctx, RecoverySnapshotKind, summaryLabel, nil,
			workspaceArchiveScope{AllIgnored: false})
	})
}

func (s *gitSession) discardFile(ctx context.Context, file File) error {
	if !file.Tracked {
		if file.Staged {
			// The caller holds the mutation lock and has its own recovery
			// point, so this must not go through the journaled Unstage.
			if err := s.git.WorkingTree.UnStageFile(fileNames(file), file.Tracked); err != nil {
				return fmt.Errorf("unstage file: %w", err)
			}
		}
		path, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path)
		if err != nil {
			return err
		}
		if err := s.fileService().RemoveAll(path); err != nil {
			return fmt.Errorf("remove untracked file: %w", err)
		}
		return nil
	}
	if file.PreviousPath != "" || (file.Added && !file.Staged) {
		return s.discardAddedOrRenamed(file)
	}
	if err := s.git.WorkingTree.DiscardAllFileChanges(modelFile(file)); err != nil {
		return fmt.Errorf("discard file changes: %w", err)
	}
	return nil
}

// discardAddedOrRenamed takes back a rename, or a file that was only entered
// in the index with "git add -N": the index entries go back to HEAD, the old
// name of a rename is restored, and the new file is removed. Git's own helper
// removes it relative to the process's directory, which is not the repository.
func (s *gitSession) discardAddedOrRenamed(file File) error {
	reset := append([]string{"git", "--literal-pathspecs", "reset", "-q", "--"}, fileNames(file)...)
	if err := s.cmd.New(reset).Run(); err != nil {
		return fmt.Errorf("unstage file: %w", err)
	}
	if file.PreviousPath != "" {
		if err := s.cmd.New([]string{"git", "--literal-pathspecs", "checkout", "--", file.PreviousPath}).Run(); err != nil {
			return fmt.Errorf("restore the old name %s: %w", file.PreviousPath, err)
		}
	}
	path, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path)
	if err != nil {
		return err
	}
	if err := s.fileService().RemoveAll(path); err != nil {
		return fmt.Errorf("remove the new file: %w", err)
	}
	return nil
}

func (s *gitSession) Discard(ctx context.Context, file File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if file.HasMergeConflicts {
		return fmt.Errorf("resolve merge conflicts before discarding %s", file.Path)
	}
	if !SafetyJournalEnabled() {
		// Saving the whole workspace first can take many seconds in a large
		// checkout, so only this file is kept.
		return s.mutatePaths(ctx, OperationDiscard, "Discard "+file.Path, fileNames(file), func() error { return s.discardFile(ctx, file) })
	}
	_, record, err := s.captureAndBeginOperation(ctx, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureChangesSnapshot(ctx, "Discard "+file.Path, fileNames(file))
	}, OperationDiscard, "Discard "+file.Path, UndoRestoreWork)
	if err != nil {
		return err
	}
	if err := s.discardFile(ctx, file); err != nil {
		return s.failJournalOperation(record, err)
	}
	enterStep(ctx, StepVerify)
	if err := s.completeJournalOperation(record, nil); err != nil {
		return err
	}
	return s.pruneRecovery(ctx)
}

func (s *gitSession) DiscardFiles(ctx context.Context, files []File) error {
	return s.discardFiles(ctx, files, false)
}

// DiscardUnstaged discards what the files have beyond the index: one staged in
// part goes back to its staged version, and any other loses all its changes.
func (s *gitSession) DiscardUnstaged(ctx context.Context, files []File) error {
	return s.discardFiles(ctx, files, true)
}

func (s *gitSession) discardFiles(ctx context.Context, files []File, keepStaged bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if len(files) == 0 {
		return nil
	}
	for _, file := range files {
		if file.HasMergeConflicts {
			return fmt.Errorf("resolve merge conflicts before discarding %s", file.Path)
		}
	}
	summary := fmt.Sprintf("Discard %d changes", len(files))
	if len(files) == 1 {
		summary = "Discard " + files[0].Path
	}
	var targets []string
	for _, file := range files {
		targets = append(targets, fileNames(file)...)
	}
	if !SafetyJournalEnabled() {
		return s.mutatePaths(ctx, OperationDiscard, summary, targets, func() error { return s.discardFilesBatched(ctx, files, keepStaged) })
	}
	_, record, err := s.captureAndBeginOperation(ctx, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureChangesSnapshot(ctx, summary, targets)
	}, OperationDiscard, summary, UndoRestoreWork)
	if err != nil {
		return err
	}
	if err := s.discardFilesBatched(ctx, files, keepStaged); err != nil {
		record.Partial = len(files) > 1
		return s.failJournalOperation(record, err)
	}
	enterStep(ctx, StepVerify)
	if err := s.completeJournalOperation(record, nil); err != nil {
		return err
	}
	return s.pruneRecovery(ctx)
}

// CleanPreview lists, from `git clean -n`, the paths a clean would delete.
func (s *gitSession) CleanPreview(ctx context.Context, includeIgnored bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Names are printed as they are where that is unambiguous, not with every
	// letter outside ASCII written as a number.
	args := []string{"git", "-c", "core.quotePath=false", "clean", "-nd"}
	if includeIgnored {
		args = append(args, "-x")
	}
	// Run under ctx so closing the question stops git instead of leaving a scan
	// of a huge working tree running.
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, err
	}
	out, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, fmt.Errorf("preview clean: %w", err)
	}
	var paths []string
	for len(out) > 0 {
		var line string
		line, out, _ = strings.Cut(out, "\n")
		if rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "Would remove "); ok {
			if name, err := strconv.Unquote(rest); err == nil && strings.HasPrefix(rest, `"`) {
				rest = name
			}
			paths = append(paths, rest)
		}
	}
	return paths, nil
}

// CleanWorktree deletes the untracked files and directories, and with
// includeIgnored the ignored ones, as `git clean -fd` and `-fdx` do. Only the
// paths CleanPreview listed are deleted, so a file made since the user saw the
// list stays. The full journal saves the whole workspace first, and the
// essential one the untracked files, but not the ignored ones: dependencies and
// build output can be many gigabytes.
func (s *gitSession) CleanWorktree(ctx context.Context, includeIgnored bool, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	summary := "Remove untracked files"
	args := []string{"git", "--literal-pathspecs", "clean", "-q", "-fd"}
	if includeIgnored {
		summary = "Remove untracked and ignored files"
		args = append(args, "-x")
	}
	clean := func() error {
		for rest := paths; len(rest) > 0; {
			command := append(slices.Clone(args), "--")
			for size := 0; len(rest) > 0 && size < previewArgs; rest = rest[1:] {
				command = append(command, rest[0])
				size += len(rest[0]) + 3
			}
			if err := s.cmd.New(command).Run(); err != nil {
				return permissionFailureArgs(command, fmt.Errorf("clean: %w", err))
			}
		}
		return nil
	}
	return s.discardInWorkspace(ctx, summary, func() ([]string, error) { return s.untrackedWithin(paths) }, clean)
}

// untrackedWithin are the untracked files, not the ignored ones, that are among
// the paths or inside one of them.
func (s *gitSession) untrackedWithin(paths []string) ([]string, error) {
	files, err := s.untrackedFiles()
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(paths))
	for _, name := range paths {
		wanted[strings.TrimSuffix(name, "/")] = true
	}
	return slices.DeleteFunc(files, func(name string) bool {
		if strings.HasSuffix(name, "/") {
			return true // a repository of its own, which git clean leaves alone
		}
		for at := len(name); at >= 0; at = strings.LastIndexByte(name[:at], '/') {
			if wanted[name[:at]] {
				return false
			}
		}
		return true
	}), nil
}

// discardInWorkspace runs a Git command that discards many files at once. The
// full journal takes its recovery point of the workspace, the essential one
// copies the files targets names, and with the journal off nothing is saved.
func (s *gitSession) discardInWorkspace(ctx context.Context, summary string, targets func() ([]string, error), mutate func() error) error {
	return s.overwriteInWorkspace(ctx, OperationDiscard, summary, false, targets, mutate)
}

// overwriteInWorkspace is discardInWorkspace for any action that writes over
// files, whether or not it moves HEAD.
func (s *gitSession) overwriteInWorkspace(ctx context.Context, kind, summary string, movesHead bool, targets func() ([]string, error), mutate func() error) error {
	if CurrentSafetyLevel() != SafetyEssential {
		return s.withWorkspaceMutation(ctx, kind, summary, movesHead, mutate)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	names, err := targets()
	if err != nil {
		return err
	}
	return s.mutatePaths(ctx, kind, summary, names, func() error {
		s.denied.reset()
		return s.denied.wrap(mutate())
	})
}

// RestoreUnstaged throws away the unstaged changes of the tracked files, as
// `git restore .` does; staged changes and untracked files stay.
func (s *gitSession) RestoreUnstaged(ctx context.Context) error {
	changed := func() ([]string, error) {
		output, err := s.cmd.New([]string{"git", "diff-files", "--name-only", "-z"}).RunWithOutput()
		if err != nil {
			return nil, fmt.Errorf("list the unstaged changes: %w: %s", err, strings.TrimSpace(output))
		}
		return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
	}
	return s.discardInWorkspace(ctx, "Discard unstaged changes", changed, func() error {
		if err := s.cmd.New([]string{"git", "restore", "--", "."}).Run(); err != nil {
			return permissionFailureArgs([]string{"git", "restore", "--", "."}, fmt.Errorf("restore: %w", err))
		}
		return nil
	})
}
