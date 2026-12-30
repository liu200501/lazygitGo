package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// SquashMergedSession finds branches whose changes reached another branch as
// other commits, which Git by itself calls unmerged.
type SquashMergedSession interface {
	// BranchSquashMerged reports whether base already has every change of the
	// local branch although it has not its commits: a squash or a rebase merge
	// leaves a branch so. An empty base is the default branch; the one compared
	// with is returned.
	BranchSquashMerged(ctx context.Context, base, branch string) (string, bool, error)
}

// squashSearchLimit bounds how many commits of the base are compared with a
// branch, each of which costs a diff.
const squashSearchLimit = 2000

func (s *gitSession) BranchSquashMerged(ctx context.Context, base, branch string) (string, bool, error) {
	if base == "" {
		base = s.defaultBranchName()
	}
	if base == "" || base == branch {
		return base, false, ctx.Err()
	}
	if strings.HasPrefix(base, "-") {
		return base, false, fmt.Errorf("squash check: invalid revision %q", base)
	}
	ref := "refs/heads/" + branch
	names, err := s.quietGit(ctx, nil, "rev-parse", base+"^{commit}", ref+"^{commit}", base+"^{tree}", ref+"^{tree}")
	if err != nil {
		return base, false, fmt.Errorf("squash check: %w", err)
	}
	ids := strings.Fields(names)
	if len(ids) != 4 {
		return base, false, fmt.Errorf("squash check: unexpected revisions %q", names)
	}
	baseTip, tip, baseTree, tree := ids[0], ids[1], ids[2], ids[3]
	fork, err := s.quietGit(ctx, nil, "merge-base", baseTip, tip)
	if err != nil {
		// Histories with nothing in common have no fork.
		return base, false, ctx.Err()
	}
	if fork == tip {
		return base, false, nil // merged the ordinary way, or never moved
	}
	if forkTree, err := s.quietGit(ctx, nil, "rev-parse", fork+"^{tree}"); err != nil || forkTree == tree {
		// Commits that change nothing between them say nothing about a merge.
		return base, false, err
	}
	// Merging the branch now would change nothing: base has it all.
	check, err := s.CheckMerge(WithoutMergeCheckLog(ctx), baseTip, tip)
	switch {
	case err == nil && check.Clean && check.Tree == baseTree:
		return base, true, nil
	case err != nil && !errors.Is(err, ErrMergeCheckUnsupported):
		return base, false, err
	}
	// The same lines may have changed in base since. Then one commit of base
	// still makes the change the whole branch makes, squashed.
	count, err := s.quietGit(ctx, nil, "rev-list", "--count", fork+".."+baseTip)
	if err != nil {
		return base, false, err
	}
	if n, err := strconv.Atoi(count); err != nil || n == 0 || n > squashSearchLimit {
		return base, false, nil
	}
	// A fixed identity and date make the same object each time.
	squashed, err := s.quietGit(ctx, []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=squash@localhost", "GIT_AUTHOR_DATE=946684800 +0000",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=squash@localhost", "GIT_COMMITTER_DATE=946684800 +0000",
	}, "commit-tree", tree, "-p", fork, "-m", "squash check")
	if err != nil {
		return base, false, err
	}
	found, err := s.quietGit(ctx, nil, "cherry", baseTip, squashed)
	return base, err == nil && strings.HasPrefix(found, "- "), err
}

// quietGit reads one Git command's output, without a line in the command log:
// it is for scans of many branches.
func (s *gitSession) quietGit(ctx context.Context, env []string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var command *oscommands.CmdObj
	command, err := s.commandContext(ctx, append([]string{"git"}, args...))
	if err != nil {
		return "", err
	}
	output, err := s.runWithOutputContext(ctx, command.AddEnvVars(env...).DontLog())
	return strings.TrimSpace(output), err
}
