package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A commit split puts the changed files into several commits instead of one.
// It works on whole files: what is staged when anything is, every change
// otherwise. The groups are only a suggestion, made on this computer from the
// files' names and from which files were committed together before; nothing says
// that each commit builds on its own.

var (
	// ErrNothingToSplit says fewer than two changed files are there to divide.
	ErrNothingToSplit = errors.New("there are not enough changed files to split")
	// ErrSplitChanged says HEAD or the changes moved after the preview was made.
	ErrSplitChanged = errors.New("the branch or the changes moved since the preview")
)

// CommitSplitSession suggests how to divide the changes and makes the commits.
type CommitSplitSession interface {
	PlanCommitSplit(ctx context.Context) (CommitSplitPlan, error)
	// CommitSplit makes one commit for each part, in order, from what is
	// staged. Files of the plan in no part stay staged.
	CommitSplit(ctx context.Context, plan CommitSplitPlan, parts []CommitPart) error
}

// SplitFile is one changed file of a plan.
type SplitFile struct {
	Path         string
	PreviousPath string
	// Status is Git's letter for the change: A, M, D, T or R.
	Status string
}

func (f SplitFile) paths() []string {
	if f.PreviousPath != "" {
		return []string{f.PreviousPath, f.Path}
	}
	return []string{f.Path}
}

// CommitPart is one commit: indexes into the files of the plan, and its summary.
type CommitPart struct {
	Files   []int
	Summary string
}

// CommitSplitPlan is a suggested division of the changes.
type CommitSplitPlan struct {
	Files []SplitFile
	Parts []CommitPart
	// Staged says the files are the staged ones. Otherwise nothing was staged,
	// and they must be staged before CommitSplit.
	Staged bool

	head, index string
}

// SplitStoppedError says a commit of a split failed. Those before it were
// made; the files of the others are still staged.
type SplitStoppedError struct {
	Done, Total int
	Err         error
}

func (e *SplitStoppedError) Error() string {
	return fmt.Sprintf("%d of %d commits were made, the other files are still staged: %v", e.Done, e.Total, e.Err)
}

func (e *SplitStoppedError) Unwrap() error { return e.Err }

// splitState refuses a split where one cannot be made, and gives HEAD, empty
// before the first commit.
func (s *gitSession) splitState(ctx context.Context) (string, error) {
	if s.jj.enabled() {
		return "", fmt.Errorf("split into commits: use jj split in a jj repository")
	}
	if state := s.workingTreeState(); state.Any() {
		return "", fmt.Errorf("finish or abort the %s in progress first", state.Effective().CommandName())
	}
	head, err := s.absorbID(ctx, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err != nil {
		return "", ctx.Err()
	}
	return head, nil
}

// PlanCommitSplit implements CommitSplitSession.
func (s *gitSession) PlanCommitSplit(ctx context.Context) (CommitSplitPlan, error) {
	var plan CommitSplitPlan
	var err error
	if plan.head, err = s.splitState(ctx); err != nil {
		return plan, err
	}
	if plan.index, err = s.absorbID(ctx, "write-tree"); err != nil {
		return plan, fmt.Errorf("resolve merge conflicts before committing: %w", err)
	}
	out, err := s.absorbGit(ctx, "", "diff", "--cached", "--name-status", "-z", "-M", "--no-ext-diff")
	if err != nil {
		return plan, err
	}
	plan.Files = parseSplitNameStatus(out)
	plan.Staged = len(plan.Files) > 0
	if !plan.Staged {
		out, err := s.absorbGit(ctx, "", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
		if err != nil {
			return plan, err
		}
		plan.Files = parseSplitStatus(out)
	}
	if len(plan.Files) < 2 {
		return plan, ErrNothingToSplit
	}
	var history []splitCommit
	if plan.head != "" {
		// Only a hint: a history that cannot be read leaves the names to go by.
		log, err := s.absorbGit(ctx, "", "log", "--max-count=400", "--no-merges", "--no-show-signature", "--no-renames",
			"--name-only", "-z", "--format=%x01%s%x02", "HEAD", "--")
		if ctx.Err() != nil {
			return plan, ctx.Err()
		}
		if err == nil {
			history = parseSplitHistory(log)
		}
	}
	plan.Parts = suggestCommitParts(plan.Files, history)
	return plan, nil
}

func parseSplitNameStatus(out string) []SplitFile {
	var files []SplitFile
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status := fields[i]
		if status == "" {
			break
		}
		file := SplitFile{Status: status[:1], Path: fields[i+1]}
		if (file.Status == "R" || file.Status == "C") && i+2 < len(fields) {
			if file.Status == "R" {
				file.PreviousPath = fields[i+1]
			} else {
				file.Status = "A"
			}
			file.Path = fields[i+2]
			i++
		}
		files = append(files, file)
	}
	return files
}

func parseSplitStatus(out string) []SplitFile {
	var files []SplitFile
	for entry := range strings.SplitSeq(out, "\x00") {
		if len(entry) < 4 {
			continue
		}
		status := strings.TrimSpace(entry[:2])[:1]
		if status == "?" {
			status = "A"
		}
		files = append(files, SplitFile{Path: entry[3:], Status: status})
	}
	return files
}

// CommitSplit implements CommitSplitSession.
func (s *gitSession) CommitSplit(ctx context.Context, plan CommitSplitPlan, parts []CommitPart) error {
	if len(parts) == 0 {
		return fmt.Errorf("split into commits: no commit was chosen")
	}
	owner := map[string]int{}
	for n, part := range parts {
		if strings.TrimSpace(part.Summary) == "" {
			return fmt.Errorf("commit summary is required")
		}
		if len(part.Files) == 0 {
			return fmt.Errorf("split into commits: a commit has no files")
		}
		for _, i := range part.Files {
			if i < 0 || i >= len(plan.Files) {
				return fmt.Errorf("split into commits: the preview and its choices differ")
			}
			for _, path := range plan.Files[i].paths() {
				if _, taken := owner[path]; taken {
					return fmt.Errorf("split into commits: %s is in two commits", path)
				}
				owner[path] = n
			}
		}
	}
	if err := s.commitReadiness(false); err != nil {
		return err
	}
	summary := fmt.Sprintf("Split changes into %d commits", len(parts))
	return s.withWorkspaceMutation(ctx, OperationCommit, summary, true, func() error {
		head, err := s.splitState(ctx)
		if err != nil {
			return err
		}
		index, err := s.absorbID(ctx, "write-tree")
		if err != nil {
			return err
		}
		if head != plan.head || plan.Staged && index != plan.index {
			return ErrSplitChanged
		}
		done := 0
		for n, part := range parts {
			err := ctx.Err()
			if err == nil {
				err = s.commitSplitPart(ctx, plan, part, n, owner)
			}
			if err != nil {
				if done == 0 {
					return err
				}
				return &SplitStoppedError{Done: done, Total: len(parts), Err: err}
			}
			done++
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureWorkSnapshotWithIgnored(ctx, RecoverySnapshotKind, summary, nil,
			workspaceArchiveScope{AllIgnored: false})
	})
}

// commitSplitPart commits the files of one part from a copy of the index in
// which every other staged file is as HEAD has it. The index itself keeps the
// files of the later commits staged, so a commit that fails loses nothing.
func (s *gitSession) commitSplitPart(ctx context.Context, plan CommitSplitPlan, part CommitPart, n int, owner map[string]int) error {
	selected := map[string]bool{}
	for _, i := range part.Files {
		for _, path := range plan.Files[i].paths() {
			selected[path] = true
		}
	}
	indexPath, err := s.gitText("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return fmt.Errorf("find the index: %w", err)
	}
	// Read before the index itself; see keepIndexTime.
	info, err := s.fileService().Stat(indexPath)
	if err != nil {
		return fmt.Errorf("read the index: %w", err)
	}
	index, err := s.fileService().ReadFile(indexPath)
	if err != nil {
		return fmt.Errorf("read the index: %w", err)
	}
	copyName, removeCopy, err := s.temporaryFile("lazygitgo-split-index-", index, 0o600)
	if err != nil {
		return err
	}
	defer removeCopy()
	if err := s.keepIndexTime(copyName, info); err != nil {
		return fmt.Errorf("copy the index: %w", err)
	}
	if err := s.indexWithOnly(copyName, selected); err != nil {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + copyName}
	expected, err := s.historyChangeGitEnv(ctx, env, "", "write-tree")
	if err != nil {
		return err
	}
	expected = strings.TrimSpace(expected)
	staged, err := s.historyChangeGitEnv(ctx, env, "", "diff", "--cached", "--name-only", "-z", "--no-renames", "--no-ext-diff")
	if err != nil {
		return err
	}
	if staged == "" {
		// The files are no longer staged, or a hook of an earlier commit
		// already took them in.
		if n > 0 {
			return nil
		}
		return ErrSplitChanged
	}
	// As Commit does it: hooks run, and a commit that began is not cancelled.
	args := []string{"git", "commit", "-m", strings.TrimSpace(part.Summary)}
	if output, err := s.cmd.New(args).AddEnvVars(append(env, GitHookJudgedEnv+"=1")...).RunWithOutput(); err != nil {
		return s.commitError(fmt.Errorf("create commit: %w: %s", err, strings.TrimSpace(output)), output)
	}
	// A hook may have committed other content than was staged, as a formatter
	// does. The index must follow it, or it would stage taking that back.
	tree, err := s.gitText("rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(tree) == expected {
		return nil
	}
	changed, err := s.gitText("diff-tree", "-r", "-z", "--name-only", "--no-renames", expected, strings.TrimSpace(tree))
	if err != nil {
		return err
	}
	var paths []string
	for path := range strings.SplitSeq(strings.TrimSpace(changed), "\x00") {
		if later, ok := owner[path]; path != "" && (!ok || later <= n) {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	slices.Sort(paths)
	command := append([]string{"git", "--literal-pathspecs", "reset", "-q", "HEAD", "--"}, paths...)
	if output, err := s.cmd.New(command).RunWithOutput(); err != nil {
		return fmt.Errorf("take over what a hook changed: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}
