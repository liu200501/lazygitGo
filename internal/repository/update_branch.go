package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/gocui"
)

// BaseUpdate is what UpdateBranchFromBase did.
type BaseUpdate struct {
	// Base is the remote branch the current branch was rebased onto.
	Base string
	// Backup names the branch that kept the old tip. Empty when the branch
	// already contained Base and nothing was changed.
	Backup string
}

// BaseUpdateSession is an optional extension of Session: bring the current
// branch up to date with the repository's default branch in one step.
type BaseUpdateSession interface {
	// UpdateBranchFromBase fetches the remote, saves the current tip under a
	// backup branch, then rebases the current branch onto base, a remote
	// branch such as origin/main. An empty base means the remote's default
	// branch. A rebase that stops on a conflict returns an error and leaves the
	// rebase in progress for the conflict resolver; the backup is kept.
	UpdateBranchFromBase(ctx context.Context, base string) (BaseUpdate, error)
}

// defaultRemoteBase is the remote-tracking branch work is compared with:
// origin's HEAD when it is known, else a conventional default branch.
func (s *gitSession) defaultRemoteBase() (string, error) {
	if out, err := s.gitText("symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil && strings.Contains(out, "/") {
		return out, nil
	}
	for _, name := range []string{"origin/main", "origin/master", "origin/trunk", "origin/develop"} {
		if err := s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", "refs/remotes/" + name}).Run(); err == nil {
			return name, nil
		}
	}
	return "", errors.New("update branch: the remote's default branch is unknown; fetch first or pick a branch to rebase onto")
}

func (s *gitSession) UpdateBranchFromBase(ctx context.Context, base string) (BaseUpdate, error) {
	if err := ctx.Err(); err != nil {
		return BaseUpdate{}, err
	}
	current, err := s.currentBranch()
	if err != nil {
		return BaseUpdate{}, err
	}
	explicit := strings.TrimSpace(base) != ""
	base = strings.TrimSpace(base)
	if !explicit {
		if base, err = s.defaultRemoteBase(); err != nil {
			return BaseUpdate{}, err
		}
	}
	slash := strings.Index(base, "/")
	if slash <= 0 || slash == len(base)-1 {
		return BaseUpdate{}, fmt.Errorf("update branch: %q is not a remote branch such as origin/main", base)
	}
	remote := base[:slash]
	if err := s.git.Sync.FetchRemote(gocui.NewFakeTask(), remote); err != nil {
		return BaseUpdate{}, fmt.Errorf("fetch %s: %w", remote, safeNetworkError(err, false))
	}
	if explicit {
		if err := s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", "refs/remotes/" + base}).Run(); err != nil {
			return BaseUpdate{}, fmt.Errorf("update branch: %s was not found on the remote", base)
		}
	}
	if current.Name == strings.TrimPrefix(base, remote+"/") {
		return BaseUpdate{}, fmt.Errorf("update branch: %s is the default branch; pull it instead", current.Name)
	}
	update := BaseUpdate{Base: base}
	if s.cmd.New([]string{"git", "merge-base", "--is-ancestor", base, "HEAD"}).Run() == nil {
		return update, nil
	}
	backup := fmt.Sprintf("backup/%s-%s", current.Name, time.Now().Format("20060102-150405"))
	if output, err := s.cmd.New([]string{"git", "branch", backup, "HEAD"}).RunWithOutput(); err != nil {
		return BaseUpdate{}, fmt.Errorf("update branch: save backup %s: %w: %s", backup, err, strings.TrimSpace(output))
	}
	update.Backup = backup
	if err := s.RebaseOntoBranch(ctx, base); err != nil {
		return update, err
	}
	return update, nil
}
