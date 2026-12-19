package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/gocui"
)

// BranchUpdates is what UpdateAllBranches did with the branches that were
// behind, or could not be looked at.
type BranchUpdates struct {
	// Updated were fast-forwarded to their upstream.
	Updated []string
	// Diverged have commits of their own as well as new ones upstream, and
	// were left alone.
	Diverged []string
	// Failed holds "name: reason" for branches that could not be moved.
	Failed []string
}

// BranchToolsSession is an optional extension of Session with the Branches
// page's repository-wide tools.
type BranchToolsSession interface {
	// UpdateAllBranches fetches the upstream remotes, then fast-forwards every
	// local branch that is only behind. No branch is merged, rebased or reset.
	UpdateAllBranches(context.Context) (BranchUpdates, error)
	// BranchNotes reads branch.<name>.description of every branch.
	BranchNotes(context.Context) (map[string]string, error)
	// SetBranchNote writes a branch's description; an empty one removes it.
	SetBranchNote(ctx context.Context, name, note string) error
}

func (s *gitSession) UpdateAllBranches(ctx context.Context) (BranchUpdates, error) {
	var report BranchUpdates
	if err := ctx.Err(); err != nil {
		return report, err
	}
	list, err := s.gitText("for-each-ref",
		"--format=%(refname)%09%(upstream)%09%(upstream:remotename)%09%(HEAD)", "refs/heads")
	if err != nil {
		return report, fmt.Errorf("update branches: %w", err)
	}
	fetched := map[string]error{}
	for _, line := range strings.Split(list, "\n") {
		// The listing is trimmed, so its last line can end early.
		fields := strings.Split(line, "\t")
		if len(fields) < 3 || fields[1] == "" {
			continue
		}
		name := strings.TrimPrefix(fields[0], "refs/heads/")
		upstream, remote := fields[1], fields[2]
		head := len(fields) > 3 && strings.TrimSpace(fields[3]) == "*"
		if remote != "" && remote != "." {
			fetchErr, done := fetched[remote]
			if !done {
				if err := s.git.Sync.FetchRemote(gocui.NewFakeTask(), remote); err != nil {
					fetchErr = safeNetworkError(err, false)
				}
				fetched[remote] = fetchErr
			}
			if fetchErr != nil {
				report.Failed = append(report.Failed, name+": "+fetchErr.Error())
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
		counts, err := s.gitText("rev-list", "--left-right", "--count", "refs/heads/"+name+"..."+upstream)
		if err != nil {
			// The upstream is gone: there is nothing to update to.
			continue
		}
		sides := strings.Fields(counts)
		if len(sides) != 2 || sides[1] == "0" {
			continue
		}
		if sides[0] != "0" {
			report.Diverged = append(report.Diverged, name)
			continue
		}
		if head {
			// git merge --ff-only refuses to overwrite uncommitted work.
			err = s.git.Branch.FastForwardMerge(upstream, "", "")
		} else {
			err = s.fastForwardNonCheckoutBranch(name, upstream)
		}
		if err != nil {
			report.Failed = append(report.Failed, name+": "+err.Error())
			continue
		}
		report.Updated = append(report.Updated, name)
	}
	return report, nil
}

func (s *gitSession) BranchNotes(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Exit status 1 is simply no description anywhere.
	output, _, err := s.cmd.New([]string{"git", "config", "--null", "--get-regexp", `^branch\..*\.description$`}).DontLog().RunWithOutputs()
	notes := map[string]string{}
	if err != nil && output == "" {
		return notes, nil
	}
	for _, entry := range strings.Split(output, "\x00") {
		key, value, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "branch."), ".description")
		if value = strings.TrimSpace(value); value != "" {
			notes[name] = value
		}
	}
	return notes, nil
}

func (s *gitSession) SetBranchNote(ctx context.Context, name, note string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.gitText("rev-parse", "--verify", "refs/heads/"+name); err != nil {
		return fmt.Errorf("branch note: %s is not a local branch", name)
	}
	key, note := "branch."+name+".description", strings.TrimSpace(note)
	args := []string{"git", "config", "--local", key, note}
	if note == "" {
		if _, err := s.gitText("config", "--local", "--get", key); err != nil {
			return nil
		}
		args = []string{"git", "config", "--local", "--unset-all", key}
	}
	if output, err := s.cmd.New(args).RunWithOutput(); err != nil {
		return fmt.Errorf("branch note: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}
