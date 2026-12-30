package repository

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/models"
	"github.com/jesseduffield/lazygit/pkg/gocui"
)

func (s *gitSession) CheckoutBranch(ctx context.Context, name string) error {
	return s.withWorkspaceMutation(ctx, OperationCheckout, "Checkout "+name, true, func() error {
		if err := s.git.Branch.Checkout(name, git_commands.CheckoutOptions{}); err != nil {
			return fmt.Errorf("checkout branch: %w", err)
		}
		return nil
	})
}

func (s *gitSession) CreateBranch(ctx context.Context, name string, base string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("branch name is required")
	}
	if base == "" {
		base = "HEAD"
	}
	return s.withWorkspaceMutation(ctx, OperationBranchCreate, "Create "+name+" from "+base, true, func() error {
		if err := s.git.Branch.New(name, base); err != nil {
			return fmt.Errorf("create branch: %w", err)
		}
		return nil
	})
}

func (s *gitSession) DeleteBranch(ctx context.Context, name string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	tip, err := s.gitText("rev-parse", "--verify", "refs/heads/"+name)
	if err != nil {
		return fmt.Errorf("delete branch: read its tip: %w", err)
	}
	if !SafetyJournalEnabled() {
		if err := s.deleteBranchAtTip(name, strings.TrimSpace(tip), force); err != nil {
			return fmt.Errorf("delete branch: %w", err)
		}
		return nil
	}
	// Deleting a branch removes a ref and leaves every file alone: no workspace
	// snapshot (it reads the whole tree), only the pinned tip to recreate it.
	record, err := s.beginOperation(OperationBranchDelete, "Delete branch "+name, UndoRecreateBranch, nil)
	if err != nil {
		return err
	}
	record.Branch, record.ObjectID = name, strings.TrimSpace(tip)
	if record, err = s.pinOperationBefore(record); err != nil {
		return err
	}
	if err := s.deleteBranchAtTip(name, strings.TrimSpace(tip), force); err != nil {
		return s.failJournalOperation(record, fmt.Errorf("delete branch: %w", err))
	}
	return s.completeJournalOperation(record, nil)
}

func (s *gitSession) RenameBranch(ctx context.Context, oldName string, newName string) error {
	if strings.TrimSpace(newName) == "" {
		return fmt.Errorf("branch name is required")
	}
	summary := "Rename " + oldName + " to " + newName
	return s.withWorkspaceMutation(ctx, OperationBranchRename, summary, true, func() error {
		if err := s.git.Branch.Rename(oldName, newName); err != nil {
			return fmt.Errorf("rename branch: %w", err)
		}
		return nil
	})
}

func (s *gitSession) MergeBranch(ctx context.Context, name string) error {
	summary := "Merge " + name
	return s.withWorkspaceMutation(ctx, OperationMerge, summary, true, func() error {
		if err := s.git.Branch.Merge(name, git_commands.MERGE_VARIANT_REGULAR); err != nil {
			return fmt.Errorf("merge branch: %w", err)
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureRefMutationSnapshot(ctx, summary, name)
	})
}

func (s *gitSession) Fetch(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.jj.enabled() {
		return s.jjFetch(ctx, "--all-remotes")
	}
	if err := s.git.Sync.Fetch(nil); err != nil {
		return fmt.Errorf("fetch: %w", safeNetworkError(err, false))
	}
	return nil
}

func (s *gitSession) FetchRemote(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("fetch: remote name is required")
	}
	if s.jj.enabled() {
		return s.jjFetch(ctx, "--remote=exact:"+jjQuote(name))
	}
	if err := s.git.Sync.FetchRemote(gocui.NewFakeTask(), name); err != nil {
		return fmt.Errorf("fetch %s: %w", name, safeNetworkError(err, false))
	}
	return nil
}

func (s *gitSession) Pull(ctx context.Context) error {
	return s.pull(ctx, pullConfigured, false)
}

func (s *gitSession) PullWithStrategy(ctx context.Context, strategy PullStrategy) error {
	if strategy != PullMerge && strategy != PullRebase {
		return fmt.Errorf("pull: unknown reconciliation strategy %d", strategy)
	}
	return s.pull(ctx, strategy, false)
}

func (s *gitSession) pull(ctx context.Context, strategy PullStrategy, autostash bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	branch, err := s.currentBranch()
	if err != nil {
		return err
	}
	if branch.UpstreamRemote == "" || branch.UpstreamBranch == "" {
		return fmt.Errorf("pull: branch %s: %w", branch.Name, ErrNoUpstream)
	}
	var journal *OperationRecord
	if strategy == PullRebase {
		unlock := s.lockWorktreeMutation()
		defer unlock()
		if safetyRecords() {
			record, recordErr := s.beginOperation(OperationRebase, "Pull with rebase", "", nil)
			if recordErr != nil {
				return recordErr
			}
			journal = &record
		}
	}
	var pullErr error
	if strategy == pullConfigured && !autostash {
		pullErr = s.git.Sync.Pull(nil, git_commands.PullOptions{
			RemoteName: branch.UpstreamRemote,
			BranchName: branch.UpstreamBranch,
		})
	} else {
		args := []string{"git", "pull", "--no-edit"}
		switch strategy {
		case PullMerge:
			args = append(args, "--no-rebase")
		case PullRebase:
			args = append(args, "--rebase")
		}
		if autostash {
			args = append(args, "--autostash")
		}
		args = append(args, branch.UpstreamRemote, "refs/heads/"+branch.UpstreamBranch)
		pullErr = s.cmd.New(args).
			AddEnvVars("GIT_SEQUENCE_EDITOR=:").
			PromptOnCredentialRequest(nil).
			Run()
	}
	if pullErr != nil {
		if blocked := pullBlocked(pullErr, strategy); blocked != nil {
			pullErr = fmt.Errorf("pull: %w", blocked)
		} else if text := strings.ToLower(pullErr.Error()); containsAny(text, "not possible to fast-forward", "can't be fast-forwarded") {
			// pull.ff=only leaves the same choice as no setting at all.
			pullErr = fmt.Errorf("pull: %w: %s", ErrPullDiverged, RedactSecrets(pullErr.Error()))
		} else {
			pullErr = fmt.Errorf("pull: %w", safeNetworkError(pullErr, false))
		}
		if journal != nil {
			return s.finishStartedJournalOperation(*journal, OperationTypePullRebase, pullErr)
		}
		return pullErr
	}
	if journal != nil {
		return s.completeJournalOperation(*journal, nil)
	}
	return nil
}

func (s *gitSession) Push(ctx context.Context) error {
	return s.push(ctx, false, false)
}

func (s *gitSession) ForcePushWithLease(ctx context.Context) error {
	return s.push(ctx, true, false)
}

// PushFollowTags pushes the current branch and carries the tags that point
// at the pushed commits, like git push --follow-tags.
func (s *gitSession) PushFollowTags(ctx context.Context) error {
	return s.push(ctx, false, true)
}

func (s *gitSession) push(ctx context.Context, force bool, followTags bool) error {
	branch, err := s.currentBranch()
	if err != nil {
		return err
	}
	return s.pushBranchRef(ctx, branch, force, followTags)
}

// pushBranchRef pushes branch to its resolved remote, setting the upstream
// when it has none. Every push that chooses no remote of its own funnels
// through here so the resolution rules stay identical.
func (s *gitSession) pushBranchRef(ctx context.Context, branch *models.Branch, force bool, followTags bool, lease ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	to, err := s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote)
	if err != nil {
		return err
	}
	return s.pushBranchTo(ctx, branch.Name, to, force, followTags, lease...)
}

func (s *gitSession) pushBranchTo(ctx context.Context, name string, to pushDestination, force bool, followTags bool, lease ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, target, setUpstream := to.remote, to.target, to.setUpstream

	args := []string{"git", "push"}
	if force {
		flag := "--force-with-lease"
		if len(lease) > 0 {
			flag += "=" + lease[0]
		}
		args = append(args, flag)
	}
	if followTags {
		args = append(args, "--follow-tags")
	}
	if setUpstream {
		args = append(args, "--set-upstream")
	}
	args = append(args, remote, fmt.Sprintf("refs/heads/%s:refs/heads/%s", name, target))
	err := s.cmd.New(args).AddEnvVars(GitHookJudgedEnv + "=1").StreamOutput().PromptOnCredentialRequest(nil).Run()
	if err != nil {
		// StreamOutput preserves mixed stdout/stderr and avoids classifying a
		// local hook failure from an otherwise uninformative exit status.
		return fmt.Errorf("push: %w", s.pushError(err, force))
	}
	return nil
}

// PushStack pushes the given branches oldest first, then reports success.
// It is used for stacked branches: the caller passes ancestors of the current
// branch that have unpushed commits. Every push reports progress through the
// command log; a failure stops the stack and is a StackPushError.
func (s *gitSession) PushStack(ctx context.Context, branches []string) error {
	for i, name := range branches {
		branch, err := s.localBranch(name)
		if err == nil {
			err = s.pushBranchRef(ctx, branch, false, false)
		}
		if err != nil {
			return &StackPushError{Branch: name, Pushed: branches[:i], Err: err}
		}
	}
	return nil
}

// StackPushError says which of several branches stopped a push, and which had
// been pushed before it.
type StackPushError struct {
	Branch string
	Pushed []string
	Err    error
}

func (e *StackPushError) Error() string { return "push " + e.Branch + ": " + e.Err.Error() }
func (e *StackPushError) Unwrap() error { return e.Err }

// stackedBranch is one ancestor of HEAD with unpushed commits.
type stackedBranch struct {
	name  string
	depth int
}

// StackedBranches lists local branches beneath the current one in a stacked
// workflow: ancestors of HEAD that track an upstream and are ahead of it.
// The result is ordered oldest first so a caller can push the whole stack in
// one go. Branches without an upstream are skipped: without one there is no
// notion of "unpushed" to check.
func (s *gitSession) StackedBranches(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	current, err := s.currentBranch()
	if err != nil {
		return nil, nil
	}
	currentName := current.Name
	output, err := s.cmd.New([]string{"git", "for-each-ref", "--format", "%(refname:short)%09%(upstream:short)", "refs/heads"}).DontLog().RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("list branches: %w", err)
	}
	type candidate struct {
		name   string
		behind int
	}
	var candidates []candidate
	for _, line := range strings.Split(output, "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, upstream, ok := strings.Cut(line, "\t")
		name = strings.TrimSpace(name)
		upstream = strings.TrimSpace(upstream)
		if !ok || name == "" || name == currentName || upstream == "" {
			continue
		}
		// Skip branches whose upstream is gone: there is nothing to be
		// ahead of.
		count, err := s.cmd.New([]string{"git", "rev-list", "--count", upstream + ".." + name}).DontLog().RunWithOutput()
		if err != nil {
			continue
		}
		ahead, err := strconv.Atoi(strings.TrimSpace(count))
		if err != nil || ahead == 0 {
			continue
		}
		// Only branches contained in HEAD are part of this stack.
		if err := s.cmd.New([]string{"git", "merge-base", "--is-ancestor", name, "HEAD"}).DontLog().Run(); err != nil {
			continue
		}
		depth, err := s.cmd.New([]string{"git", "rev-list", "--count", name + "..HEAD"}).DontLog().RunWithOutput()
		if err != nil {
			continue
		}
		d, err := strconv.Atoi(strings.TrimSpace(depth))
		if err != nil {
			continue
		}
		candidates = append(candidates, candidate{name: name, behind: d})
	}
	// Deeper ancestors first: their distance from HEAD is larger.
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].behind > candidates[j].behind })
	names := make([]string, 0, len(candidates))
	for _, c := range candidates {
		names = append(names, c.name)
	}
	return names, nil
}

// PushAllTags publishes every tag to the remote the current branch would
// push to.
func (s *gitSession) PushAllTags(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, err := s.pushRemoteName()
	if err != nil {
		return err
	}
	if out, err := s.cmd.New([]string{"git", "push", remote, "--tags"}).PromptOnCredentialRequest(nil).RunWithOutput(); err != nil {
		return fmt.Errorf("push tags: %w%s", err, commandOutputSummary(out))
	}
	return nil
}

// FetchTags downloads every tag the remotes have, as `git fetch --tags` does.
// It only adds tags: one that exists locally with another target is reported
// by Git and left as it is.
func (s *gitSession) FetchTags(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if out, err := s.cmd.New([]string{"git", "fetch", "--tags"}).PromptOnCredentialRequest(nil).RunWithOutput(); err != nil {
		return fmt.Errorf("fetch tags: %w%s", err, commandOutputSummary(out))
	}
	return nil
}

// DeleteRemoteTag removes the tag from the remote without touching the
// local tag.
func (s *gitSession) DeleteRemoteTag(ctx context.Context, remote string, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote = strings.TrimSpace(remote)
	name = strings.TrimSpace(name)
	if remote == "" || name == "" {
		return fmt.Errorf("remote tag: remote and tag name are required")
	}
	if out, err := s.cmd.New([]string{"git", "push", remote, ":refs/tags/" + name}).PromptOnCredentialRequest(nil).RunWithOutput(); err != nil {
		return fmt.Errorf("delete remote tag %s: %w%s", name, err, commandOutputSummary(out))
	}
	return nil
}

// pushRemoteName resolves the remote the current branch would push to.
func (s *gitSession) pushRemoteName() (string, error) {
	branch, err := s.currentBranch()
	if err == nil {
		if branch.PushRemote != "" {
			return branch.PushRemote, nil
		}
		if branch.UpstreamRemote != "" {
			return branch.UpstreamRemote, nil
		}
	}
	remotes := s.git.Loaders.RemoteLoader.GetRemotes()
	if len(remotes) == 0 {
		return "", fmt.Errorf("repository has no remotes")
	}
	return remotes[0].Name, nil
}

// FetchPrune fetches every remote and prunes remote-tracking branches whose
// upstreams disappeared.
func (s *gitSession) FetchPrune(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.jj.enabled() {
		return s.jjFetch(ctx, "--all-remotes")
	}
	if err := s.cmd.New([]string{"git", "fetch", "--all", "--prune", "--no-write-fetch-head"}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return fmt.Errorf("fetch: %w", safeNetworkError(err, false))
	}
	return nil
}

// localBranch loads the named local branch from Git.
func (s *gitSession) localBranch(name string) (*models.Branch, error) {
	branches, err := s.localBranches()
	if err != nil {
		return nil, fmt.Errorf("load branch %s: %w", name, err)
	}
	for _, branch := range branches {
		if branch.Name == name {
			return branch, nil
		}
	}
	return nil, fmt.Errorf("branch %s no longer exists", name)
}

func (s *gitSession) PullBranch(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	branch, err := s.localBranch(name)
	if err != nil {
		return err
	}
	// The checked-out branch pulls as a working-tree update, which merges
	// as the user's Git configuration says.
	if branch.Head && !branch.DetachedHead {
		return s.Pull(ctx)
	}
	upstream, err := s.fetchUpstream(branch)
	if err != nil {
		return err
	}
	if s.git.Branch.IsAncestor(upstream, branch.Name) {
		return nil // it has all of it already, and maybe commits of its own
	}
	if !s.git.Branch.IsAncestor(branch.Name, upstream) {
		return fmt.Errorf("pull: %s cannot fast-forward to %s; check it out and pull to merge", branch.Name, upstream)
	}
	return s.fastForwardNonCheckoutBranch(branch.Name, upstream)
}

func (s *gitSession) FastForwardBranch(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	branch, err := s.localBranch(name)
	if err != nil {
		return err
	}
	upstream, err := s.fetchUpstream(branch)
	if err != nil {
		return err
	}
	if s.git.Branch.IsAncestor(upstream, branch.Name) {
		return nil // it has all of it already, and maybe commits of its own
	}
	if !s.git.Branch.IsAncestor(branch.Name, upstream) {
		return fmt.Errorf("fast-forward: %s has diverged from %s", branch.Name, upstream)
	}
	if branch.Head && !branch.DetachedHead {
		// The checked-out branch takes its working tree along.
		if err := s.git.Branch.FastForwardMerge(upstream, "", ""); err != nil {
			return fmt.Errorf("fast-forward: %w", err)
		}
		return nil
	}
	return s.fastForwardNonCheckoutBranch(branch.Name, upstream)
}

// fastForwardNonCheckoutBranch updates only a branch which is not checked
// out in a linked worktree. Otherwise updating the ref alone would leave the
// other worktree's index and files behind. The old expected tip makes the ref
// operation conditional as well, so a concurrent branch advance is preserved.
func (s *gitSession) fastForwardNonCheckoutBranch(name, upstream string) error {
	checkedOut, err := s.linkedWorktreeFor(name)
	if err != nil {
		return err
	}
	if checkedOut != "" {
		return fmt.Errorf("branch %s is checked out in %s; update it there", name, checkedOut)
	}
	oldTip, err := s.gitText("rev-parse", "--verify", "refs/heads/"+name)
	if err != nil {
		return fmt.Errorf("fast-forward: %w", err)
	}
	newTip, err := s.gitText("rev-parse", "--verify", strings.TrimSpace(upstream))
	if err != nil {
		return fmt.Errorf("fast-forward: %w", err)
	}
	if !s.git.Branch.IsAncestor(strings.TrimSpace(oldTip), strings.TrimSpace(newTip)) {
		return fmt.Errorf("fast-forward: %s has diverged from %s", name, upstream)
	}
	output, err := s.cmd.New([]string{"git", "update-ref", "refs/heads/" + name,
		strings.TrimSpace(newTip), strings.TrimSpace(oldTip)}).RunWithOutput()
	if err != nil {
		return fmt.Errorf("fast-forward: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// linkedWorktreeFor returns the path of a different worktree whose checked
// out branch is name. Session paths keep local and SSH layouts distinct;
// there is deliberately no host-filesystem probe for remote worktrees.
func (s *gitSession) linkedWorktreeFor(branch string) (string, error) {
	worktrees, _, err := s.sessionWorktrees()
	if err != nil {
		return "", fmt.Errorf("list linked worktrees: %w", err)
	}
	current := strings.TrimSpace(strings.TrimSuffix(s.git.RepoPaths.WorktreePath(), "/"))
	for _, worktree := range worktrees {
		if worktree.Branch != branch {
			continue
		}
		path := strings.TrimSpace(strings.TrimSuffix(worktree.Path, "/"))
		if path != "" && path != current {
			return path, nil
		}
	}
	return "", nil
}

// fetchUpstream refreshes the remote-tracking ref a branch tracks and
// returns its name, so the branch can move to it.
func (s *gitSession) fetchUpstream(branch *models.Branch) (string, error) {
	if branch.UpstreamRemote == "" || branch.UpstreamBranch == "" {
		return "", fmt.Errorf("branch %s: %w", branch.Name, ErrNoUpstream)
	}
	if err := s.git.Sync.FetchRemoteBranches(
		gocui.NewFakeTask(),
		branch.UpstreamRemote,
		[]string{branch.UpstreamBranch},
	); err != nil {
		return "", fmt.Errorf("fetch %s: %w", branch.UpstreamRemote, safeNetworkError(err, false))
	}
	return branch.UpstreamRemote + "/" + branch.UpstreamBranch, nil
}

func (s *gitSession) RebaseOntoBranch(ctx context.Context, name string) error {
	// A plain rebase deliberately has no marked-base or --onto input. The
	// shared implementation adds --onto only for an explicitly marked commit.
	return s.rebaseOntoBranch(ctx, name, "", "", "", nil)
}

func (s *gitSession) SetUpstream(ctx context.Context, remote string, remoteBranch string, localBranch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote = strings.TrimSpace(remote)
	remoteBranch = strings.TrimSpace(remoteBranch)
	localBranch = strings.TrimSpace(localBranch)
	if remote == "" || remoteBranch == "" || localBranch == "" {
		return fmt.Errorf("set upstream: remote, remote branch, and local branch are required")
	}
	if err := s.git.Branch.SetUpstream(remote, remoteBranch, localBranch); err != nil {
		return fmt.Errorf("set upstream: %w", err)
	}
	return nil
}

func (s *gitSession) UnsetUpstream(ctx context.Context, localBranch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	localBranch = strings.TrimSpace(localBranch)
	if localBranch == "" {
		return fmt.Errorf("unset upstream: local branch is required")
	}
	if err := s.git.Branch.UnsetUpstream(localBranch); err != nil {
		return fmt.Errorf("unset upstream: %w", err)
	}
	return nil
}

func (s *gitSession) ForceCheckoutBranch(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targets := func() ([]string, error) { return s.lostToCheckout("refs/heads/"+name, name) }
	return s.overwriteInWorkspace(ctx, OperationCheckout, "Force checkout "+name, true, targets, func() error {
		if err := s.git.Branch.Checkout(name, git_commands.CheckoutOptions{Force: true}); err != nil {
			return fmt.Errorf("force checkout branch: %w", err)
		}
		return nil
	})
}

// reachRemote asks the repository at url for its branches, so that an address
// that cannot be used is never written to the configuration. An empty
// repository answers with none, which is fine.
func (s *gitSession) reachRemote(url string) error {
	if err := s.cmd.New([]string{"git", "ls-remote", "--heads", "--end-of-options", url}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return safeNetworkError(err, false)
	}
	return nil
}

func (s *gitSession) AddRemote(ctx context.Context, name string, url string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	if name == "" || url == "" {
		return fmt.Errorf("remote name and URL are required")
	}
	if urlContainsCredentials(url) {
		return fmt.Errorf("add remote: %w", ErrCredentialsInURL)
	}
	if err := s.reachRemote(url); err != nil {
		return fmt.Errorf("add remote: %w", err)
	}
	if s.jj.enabled() {
		if err := s.jjRemote(ctx, "add", "--", name, url); err != nil {
			return fmt.Errorf("add remote: %w", err)
		}
		return nil
	}
	if err := s.git.Remote.AddRemote(name, url); err != nil {
		return fmt.Errorf("add remote: %w", err)
	}
	return nil
}

func (s *gitSession) UpdateRemote(ctx context.Context, oldName string, newName string, url string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	url = strings.TrimSpace(url)
	if oldName == "" || newName == "" || url == "" {
		return fmt.Errorf("remote name and URL are required")
	}

	// The edit form receives the snapshot's redacted URL. Saving that value
	// unchanged means "leave the destination alone", not "replace the real URL
	// with its display form". Any actual edit must be credential-free.
	unchangedURL := false
	for _, remote := range s.git.Loaders.RemoteLoader.GetRemotes() {
		if remote.Name == oldName && len(remote.Urls) > 0 && url == RedactSecrets(remote.Urls[0]) {
			unchangedURL = true
			break
		}
	}
	if !unchangedURL {
		if urlContainsCredentials(url) {
			return fmt.Errorf("update remote: %w", ErrCredentialsInURL)
		}
		if err := s.reachRemote(url); err != nil {
			return fmt.Errorf("update remote URL: %w", err)
		}
		// Change the URL while the old name still identifies the remote. If the
		// subsequent rename fails, the user can retry the same edit by old name.
		setURL := func() error { return s.git.Remote.UpdateRemoteUrl(oldName, url) }
		if s.jj.enabled() {
			setURL = func() error { return s.jjRemote(ctx, "set-url", "--", oldName, url) }
		}
		if err := setURL(); err != nil {
			return fmt.Errorf("update remote URL: %w", err)
		}
	}
	if newName != oldName {
		rename := func() error { return s.git.Remote.RenameRemote(oldName, newName) }
		if s.jj.enabled() {
			rename = func() error { return s.jjRemote(ctx, "rename", "--", oldName, newName) }
		}
		if err := rename(); err != nil {
			return fmt.Errorf("rename remote: %w", err)
		}
	}
	return nil
}

func (s *gitSession) RemoveRemote(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remove := func() error { return s.git.Remote.RemoveRemote(name) }
	if s.jj.enabled() {
		remove = func() error { return s.jjRemote(ctx, "remove", "--", name) }
	}
	if err := remove(); err != nil {
		return fmt.Errorf("remove remote: %w", err)
	}
	return nil
}

func (s *gitSession) CheckoutRemoteBranch(ctx context.Context, remote string, branch string, localName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	localName = strings.TrimSpace(localName)
	if localName == "" {
		localName = branch
	}
	summary := fmt.Sprintf("Checkout %s/%s as %s", remote, branch, localName)
	return s.withWorkspaceMutation(ctx, OperationCheckout, summary, true, func() error {
		if err := s.git.Branch.New(localName, remote+"/"+branch); err != nil {
			return fmt.Errorf("checkout remote branch: %w", err)
		}
		return nil
	})
}

func (s *gitSession) DeleteRemoteBranch(ctx context.Context, remote string, branch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote = strings.TrimSpace(remote)
	branch = strings.TrimSpace(branch)
	if remote == "" || branch == "" {
		return fmt.Errorf("delete remote branch: remote and branch are required")
	}
	if err := s.git.Remote.DeleteRemoteBranch(gocui.NewFakeTask(), remote, []string{branch}); err != nil {
		return fmt.Errorf("delete remote branch %s/%s: %w", remote, branch, err)
	}
	return nil
}
