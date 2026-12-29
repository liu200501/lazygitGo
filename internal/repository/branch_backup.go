package repository

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// BranchBackupSession copies a branch to a new one without switching to it.
type BranchBackupSession interface {
	BackupBranch(ctx context.Context, source, name string) error
	// AddBranch creates the local branch name at base, a local branch or any
	// other revision, and stays on the current branch.
	AddBranch(ctx context.Context, name, base string) error
	// SaveChangesCopy puts a copy of the changes (staged, unstaged and
	// untracked) on the stash list without touching the working tree or the
	// index. It reports false when there was nothing to save.
	SaveChangesCopy(ctx context.Context, message string) (bool, error)
}

// BackupBranch creates the local branch name at the tip of the local branch
// source. Nothing is checked out: the working tree, the index and HEAD stay as
// they are, so the current branch can be backed up where it stands. An existing
// branch is never overwritten, and a name that would clash with one as a
// directory (backup against backup/x) is refused.
func (s *gitSession) BackupBranch(ctx context.Context, source, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	source, name = strings.TrimSpace(source), strings.TrimSpace(name)
	if source == "" || name == "" {
		return fmt.Errorf("backup branch: a source and a name are required")
	}
	return s.addBranchRef("backup branch", name, func() (string, error) {
		tip, err := s.gitText("rev-parse", "--verify", "--quiet", "refs/heads/"+source+"^{commit}")
		if err != nil || tip == "" {
			return "", fmt.Errorf("%s is not a local branch", source)
		}
		return tip, nil
	})
}

// AddBranch is CreateBranch without the checkout: only the ref is added, so
// uncommitted changes and conflicts cannot stand in its way.
func (s *gitSession) AddBranch(ctx context.Context, name, base string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, base = strings.TrimSpace(name), strings.TrimSpace(base)
	if name == "" {
		return fmt.Errorf("branch name is required")
	}
	if base == "" {
		base = "HEAD"
	}
	return s.addBranchRef("create branch", name, func() (string, error) {
		// A local branch comes first, as a tag may have the same name.
		for _, revision := range []string{"refs/heads/" + base, base} {
			if tip, err := s.gitText("rev-parse", "--verify", "--quiet", revision+"^{commit}"); err == nil && tip != "" {
				return tip, nil
			}
		}
		return "", fmt.Errorf("%s is not a branch or a commit", base)
	})
}

// addBranchRef adds the local branch name at the commit start tells, without
// checking it out. Its errors begin with action.
func (s *gitSession) addBranchRef(action, name string, start func() (string, error)) error {
	// Only a ref is added, so there is no workspace to snapshot. A recovery
	// point would scan every file, ignored ones included, and fail on a path it
	// cannot record, which a branch copy has no reason to do.
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if output, err := s.cmd.New([]string{"git", "check-ref-format", "--branch", name}).RunWithOutput(); err != nil {
		return fmt.Errorf("%s: %q is not a valid branch name: %s", action, name, strings.TrimSpace(output))
	}
	tip, err := start()
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	// Checked again here, not only in the dialog: the branch list the dialog
	// read may be older than the repository.
	if s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", "refs/heads/" + name}).Run() == nil {
		return fmt.Errorf("%s: a branch named %s already exists", action, name)
	}
	// Naming the commit (not the branch) pins exactly what was read above.
	if output, err := s.cmd.New([]string{"git", "branch", "--no-track", name, tip}).RunWithOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", action, err, strings.TrimSpace(output))
	}
	return nil
}

// SaveChangesCopy lists a stash entry that holds what the working tree holds
// now (staged, unstaged and untracked files, not ignored ones) without
// resetting anything. It builds the commit "git stash" would, from temporary
// indexes, so the real index and the files stay as they are:
//
//	parent 1: HEAD
//	parent 2: a commit of the real index
//	parent 3: a commit of the untracked files (only when there are any)
//	tree:     the index with every file in it as it is on disk
func (s *gitSession) SaveChangesCopy(ctx context.Context, message string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	fail := func(step string, err error, output string) (bool, error) {
		return false, fmt.Errorf("save a copy of the changes: %s: %w: %s", step, err, strings.TrimSpace(output))
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	head, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil || head == "" {
		return false, fmt.Errorf("save a copy of the changes: HEAD is required")
	}
	head = strings.TrimSpace(head)
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=recovery@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=recovery@localhost",
	}
	// newIndex is a temporary index file for git to create.
	newIndex := func(pattern string) (string, func(), error) {
		name, remove, err := s.temporaryFile(pattern, nil, 0o600)
		if err != nil {
			return "", nil, err
		}
		if err := s.fileService().Remove(name); err != nil && !os.IsNotExist(err) {
			remove()
			return "", nil, err
		}
		return name, remove, nil
	}
	commitTree := func(tree, text string, parents ...string) (string, error) {
		args := []string{"git", "commit-tree", tree}
		for _, parent := range parents {
			args = append(args, "-p", parent)
		}
		output, err := s.cmd.New(append(args, "-m", text)).AddEnvVars(identity...).RunWithOutput()
		return strings.TrimSpace(output), err
	}

	// The real index, as a commit on HEAD.
	indexTree, err := s.cmd.New([]string{"git", "write-tree"}).RunWithOutput()
	if err != nil {
		return fail("read the index", err, indexTree)
	}
	indexCommit, err := commitTree(strings.TrimSpace(indexTree), "index of "+message, head)
	if err != nil {
		return fail("write the index commit", err, indexCommit)
	}

	// Every file the index holds as it is on disk. A temporary index has no
	// cached file times, so git would read every tracked file to find what
	// changed; instead the real index names the changed files (it knows them
	// from its own cache) and only those are read into the temporary one.
	changed, stderr, err := s.readGit([]string{"git", "ls-files", "--modified", "--deleted", "-z"})
	if err != nil {
		return fail("list the changed files", err, stderr)
	}
	workTree := strings.TrimSpace(indexTree)
	if changed != "" {
		workIndex, removeWork, err := newIndex("lazygitgo-backup-work-")
		if err != nil {
			return false, err
		}
		defer removeWork()
		changedName, removeChanged, err := s.temporaryFile("lazygitgo-backup-changed-*.list", []byte(changed), 0o600)
		if err != nil {
			return false, err
		}
		defer removeChanged()
		workEnv := []string{"GIT_INDEX_FILE=" + workIndex}
		if output, err := s.cmd.New([]string{"git", "read-tree", workTree}).AddEnvVars(workEnv...).RunWithOutput(); err != nil {
			return fail("prepare the working tree index", err, output)
		}
		if output, err := s.cmd.New([]string{"git", "--literal-pathspecs", "add", "-u", "--pathspec-from-file=" + changedName, "--pathspec-file-nul"}).
			AddEnvVars(workEnv...).RunWithOutput(); err != nil {
			return fail("read the changed files", err, output)
		}
		tree, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(workEnv...).RunWithOutput()
		if err != nil {
			return fail("write the working tree", err, tree)
		}
		workTree = strings.TrimSpace(tree)
	}

	parents := []string{head, indexCommit}
	// Untracked files go in the third parent, where "git stash -u" keeps them.
	list, stderr, err := s.readGit([]string{"git", "ls-files", "--others", "--exclude-standard", "-z"})
	if err != nil {
		return fail("list the untracked files", err, stderr)
	}
	if list != "" {
		listName, removeList, err := s.temporaryFile("lazygitgo-backup-untracked-*.list", []byte(list), 0o600)
		if err != nil {
			return false, err
		}
		defer removeList()
		untrackedIndex, removeUntracked, err := newIndex("lazygitgo-backup-untracked-")
		if err != nil {
			return false, err
		}
		defer removeUntracked()
		untrackedEnv := []string{"GIT_INDEX_FILE=" + untrackedIndex}
		if output, err := s.cmd.New([]string{"git", "--literal-pathspecs", "add", "-f", "--pathspec-from-file=" + listName, "--pathspec-file-nul"}).
			AddEnvVars(untrackedEnv...).RunWithOutput(); err != nil {
			return fail("read the untracked files", err, output)
		}
		untrackedTree, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(untrackedEnv...).RunWithOutput()
		if err != nil {
			return fail("write the untracked files", err, untrackedTree)
		}
		untrackedCommit, err := commitTree(strings.TrimSpace(untrackedTree), "untracked files of "+message)
		if err != nil {
			return fail("write the untracked commit", err, untrackedCommit)
		}
		parents = append(parents, untrackedCommit)
	}

	if changed == "" && len(parents) == 2 {
		if headTree, err := s.gitText("rev-parse", head+"^{tree}"); err == nil && strings.TrimSpace(headTree) == workTree {
			return false, nil // nothing differs from HEAD
		}
	}
	commit, err := commitTree(workTree, message, parents...)
	if err != nil {
		return fail("write the stash commit", err, commit)
	}
	if output, err := s.cmd.New([]string{"git", "stash", "store", "-m", message, commit}).RunWithOutput(); err != nil {
		return fail("list the stash", err, output)
	}
	return true, nil
}

// BranchMergeSession tells whether deleting a branch would discard commits.
type BranchMergeSession interface {
	BranchUnmerged(ctx context.Context, name string) (bool, error)
}

// BranchUnmerged reports whether the local branch has commits that are neither
// in HEAD nor in its upstream: the test "git branch -d" makes before refusing.
func (s *gitSession) BranchUnmerged(ctx context.Context, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	ref := "refs/heads/" + name
	tip, err := s.gitText("rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || tip == "" {
		return false, fmt.Errorf("%s is not a local branch", name)
	}
	if s.branchTipMerged(tip, "HEAD") {
		return false, nil
	}
	upstream, upstreamErr := s.gitText("rev-parse", "--verify", ref+"@{upstream}")
	return upstreamErr != nil || !s.branchTipMerged(tip, strings.TrimSpace(upstream)), nil
}
