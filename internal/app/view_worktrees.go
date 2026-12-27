package app

import (
	"cmp"
	"context"
	"fmt"
	"os"

	s "github.com/egoist/mygo/style"

	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginCreateWorktree() {
	path := strings.TrimSpace(a.worktreePath)
	base := strings.TrimSpace(a.worktreeBase)
	branch := strings.TrimSpace(a.worktreeBranch)
	detach := a.worktreeDetach || a.worktreeTemporary
	if detach {
		branch = ""
	}
	if a.worktreeGuessRemote || a.worktreeOrphan {
		base = ""
	}
	// Git checks a local branch out only by its short name: given the full ref
	// it detaches.
	if branch == "" && !detach {
		base = strings.TrimPrefix(base, "refs/heads/")
	}
	openAfter := a.worktreeOpenAfter
	options := repository.WorktreeCreateOptions{
		Path: path, Base: base, Branch: branch, Detach: detach,
		Force: a.worktreeForce, Track: a.worktreeTrack, GuessRemote: a.worktreeGuessRemote,
		Lock: a.worktreeLock, LockReason: a.worktreeLockReason,
		Orphan: a.worktreeOrphan, NoCheckout: a.worktreeNoCheckout,
		SparsePaths: splitWorktreePaths(a.worktreeSparsePaths),
	}
	setup := worktreeSetup{Copy: a.worktreeCopy, Command: a.worktreeCommand}
	changes := a.worktreeCarry
	if !a.jjMode() {
		a.saveWorktreeSetup(setup)
	}
	a.createPreparedWorktree(options, setup, changes, func() {
		a.selectedWorktree = selectedWorktreeIndex(a.snapshot.Worktrees, path)
		a.syncWorktreeRow()
		a.worktreePath = ""
		a.worktreeBase = ""
		a.worktreeBranch = ""
		a.worktreeDetach = false
		a.worktreeForce = false
		a.worktreeTrack = false
		a.worktreeGuessRemote = false
		a.worktreeLock = false
		a.worktreeLockReason = ""
		a.worktreeOrphan = false
		a.worktreeNoCheckout = false
		a.worktreeSparsePaths = ""
		a.worktreeTemporary = false
		a.worktreeOpenAfter = false
		a.showWorktreeForm = false
		checkedOut := options.Branch
		if checkedOut == "" && !options.Detach {
			checkedOut = options.Base
		}
		a.openPreparedWorktree(repository.Worktree{Path: path, Branch: checkedOut}, setup.Command, openAfter)
	})
}

func (a *app) worktreeRefOptions() []string {
	options := []string{"HEAD"}
	seen := map[string]bool{"HEAD": true}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			options = append(options, value)
		}
	}
	for _, branch := range a.snapshot.Branches {
		add("refs/heads/" + branch.Name)
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			add("refs/remotes/" + remote.Name + "/" + branch.Name)
		}
	}
	for _, tag := range a.snapshot.Tags {
		add("refs/tags/" + tag.Name)
	}
	return options
}

func worktreePathSlug(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "/\\")
	value = strings.NewReplacer("/", "-", "\\", "-", " ", "-", ":", "-").Replace(value)
	if value == "" || value == "HEAD" {
		return "worktree"
	}
	return value
}

func (a *app) suggestedWorktreePath() string {
	name := strings.TrimSpace(a.worktreeBranch)
	if name == "" {
		name = strings.TrimSpace(a.worktreeBase)
	}
	if a.worktreeTemporary {
		name = "tmp-" + worktreePathSlug(name)
	}
	name = worktreePathSlug(name)
	if a.location.IsRemote() {
		root := path.Clean(a.snapshot.Root)
		return path.Join(path.Dir(root), path.Base(root)+"-"+name)
	}
	root := filepath.Clean(a.snapshot.Root)
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-"+name)
}

// beginWorktreeFrom opens the create form starting at what a worktree has out.
// A branch is already checked out there and Git allows it in one place, so the
// form offers a new branch off it, named after it; a detached worktree gives
// its commit, for another detached one.
func (a *app) beginWorktreeFrom(from repository.Worktree) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.worktreeDetach, a.worktreeForce, a.worktreeTrack, a.worktreeGuessRemote = false, false, false, false
	a.worktreeLock, a.worktreeOrphan, a.worktreeNoCheckout, a.worktreeTemporary = false, false, false, false
	a.worktreeLockReason, a.worktreeSparsePaths = "", ""
	a.worktreeOpenAfter = false
	a.loadWorktreeSetup()
	if from.Branch == "" {
		a.worktreeBase, a.worktreeBranch, a.worktreeDetach = from.Head, "", true
	} else {
		a.worktreeBase, a.worktreeBranch = "refs/heads/"+from.Branch, a.freeBranchName(from.Branch)
	}
	a.worktreePath = a.suggestedWorktreePath()
	a.showWorktreeForm = true
}

// freeBranchName is name with a number after it that no local branch has.
func (a *app) freeBranchName(name string) string {
	taken := func(candidate string) bool {
		for _, branch := range a.snapshot.Branches {
			if branch.Name == candidate {
				return true
			}
		}
		return false
	}
	for n := 2; ; n++ {
		if candidate := fmt.Sprintf("%s-%d", name, n); !taken(candidate) {
			return candidate
		}
	}
}

func (a *app) beginTemporaryWorktree() {
	a.worktreeOpenAfter = false
	a.loadWorktreeSetup()
	a.worktreeAdvanced = true
	a.worktreeBase = "HEAD"
	a.worktreeTemporary = true
	a.worktreeDetach = false
	a.worktreeOrphan = false
	a.worktreeBranch = ""
	a.worktreePath = a.suggestedWorktreePath()
	a.showWorktreeForm = true
}

// remoteWorktreeBranch names the local branch a remote branch gets a worktree
// on. start is the ref to create that branch from, and is empty when it already
// exists. The branch checked out here is not offered.
func (a *app) remoteWorktreeBranch(entry remoteBranchEntry) (local, start string, ok bool) {
	named := false
	for _, branch := range a.snapshot.Branches {
		if branch.UpstreamRemote == entry.remote.Name && branch.UpstreamBranch == entry.branch.Name {
			return branch.Name, "", !branch.Head
		}
		named = named || branch.Name == entry.branch.Name
	}
	for _, branch := range a.snapshot.Branches {
		if named && branch.Name == entry.branch.Name {
			return branch.Name, "", !branch.Head
		}
	}
	return entry.branch.Name, "refs/remotes/" + entry.ref(), true
}

// branchWorktree is the worktree recorded as having the branch checked out,
// whether or not its folder is still there.
func (a *app) branchWorktree(branch string) (repository.Worktree, bool) {
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Branch == branch {
			return worktree, true
		}
	}
	return repository.Worktree{}, false
}

// branchWorktreeMenuItem says whether choosing it opens a worktree or adds one.
func (a *app) branchWorktreeMenuItem(m *ui.Menu, branch, start string, chosen func()) {
	label, tip := "Open in new worktree", tr("Check this branch out in a separate worktree folder")
	if worktree, ok := a.branchWorktree(branch); ok && !worktree.Missing {
		label, tip = "Open worktree", worktree.Path
	}
	m.Item(tr(label)).Tooltip(tip).Disabled(a.actionBusy).OnClick(handler(func() {
		if chosen != nil {
			chosen()
		}
		a.openBranchWorktree(branch, start)
	}))
	if _, ok := a.branchWorktree(branch); ok {
		return
	}
	m.Item(tr("Open in new worktree (with config)")).Tooltip(tr("Choose the folder, sparse checkout and other options first")).
		Disabled(a.actionBusy).OnClick(handler(func() {
		if chosen != nil {
			chosen()
		}
		a.configureBranchWorktree(branch, start)
	}))
}

// configureBranchWorktree opens the New Worktree form filled in for the branch,
// and opens the worktree once it is made. A non-empty start is the remote ref
// the branch is created from, tracking it.
func (a *app) configureBranchWorktree(branch, start string) {
	if a.actionBusy || a.session == nil || branch == "" {
		return
	}
	// Nothing left over from an earlier, cancelled form applies to this one.
	a.worktreeDetach, a.worktreeForce, a.worktreeTrack, a.worktreeGuessRemote = false, false, false, false
	a.worktreeLock, a.worktreeOrphan, a.worktreeNoCheckout, a.worktreeTemporary = false, false, false, false
	a.worktreeLockReason, a.worktreeSparsePaths = "", ""
	a.loadWorktreeSetup()
	a.worktreeBase, a.worktreeBranch = "refs/heads/"+branch, ""
	if start != "" {
		a.worktreeBase, a.worktreeBranch, a.worktreeTrack = start, branch, true
	}
	a.worktreePath = a.freeWorktreePath(branch)
	a.worktreeOpenAfter = true
	a.showWorktreeForm = true
}

// openBranchWorktree opens the worktree that has the branch checked out, first
// adding one at the suggested path when there is none. A non-empty start
// creates the branch there, tracking it. A worktree whose folder was deleted is
// recreated where it was, once confirmed.
func (a *app) openBranchWorktree(branch, start string) {
	if a.actionBusy || a.session == nil || branch == "" {
		return
	}
	if worktree, ok := a.branchWorktree(branch); ok {
		if !worktree.Missing {
			a.openWorktree(worktree)
			return
		}
		a.confirmAttention("Recreate worktree", worktree.Path,
			"The folder of this branch's worktree is gone. This removes the old worktree record and checks the branch out there again.", func() {
				a.addBranchWorktree(repository.WorktreeCreateOptions{Path: worktree.Path, Base: branch}, branch, worktree.Path)
			})
		return
	}
	options := repository.WorktreeCreateOptions{Path: a.freeWorktreePath(branch), Base: branch}
	if start != "" {
		options.Base, options.Branch, options.Track = start, branch, true
	}
	a.addBranchWorktree(options, branch, "")
}

// addBranchWorktree adds the worktree and opens it, first removing the record
// of a stale one. Git refuses to remove a locked record, which keeps it.
func (a *app) addBranchWorktree(options repository.WorktreeCreateOptions, branch, stale string) {
	setup := a.worktreeSetup()
	create := func() {
		a.createPreparedWorktree(options, setup, worktreeChangesStay, func() {
			a.openPreparedWorktree(repository.Worktree{Path: options.Path, Branch: branch}, setup.Command, true)
		})
	}
	if stale == "" {
		create()
		return
	}
	a.beginRepositoryActionMessage(trf("Removed worktree %s", stale), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).DeleteWorktree(ctx, stale, false)
		}, create)
}

// freeWorktreePath is the suggested path for the branch, numbered when a
// worktree or, locally, any file already has it.
func (a *app) freeWorktreePath(branch string) string {
	root, join, dir, base := filepath.Clean(a.snapshot.Root), filepath.Join, filepath.Dir, filepath.Base
	if a.location.IsRemote() {
		root, join, dir, base = path.Clean(a.snapshot.Root), path.Join, path.Dir, path.Base
	}
	first := join(dir(root), base(root)+"-"+worktreePathSlug(branch))
	taken := func(candidate string) bool {
		for _, worktree := range a.snapshot.Worktrees {
			if worktree.Path == candidate {
				return true
			}
		}
		if a.location.IsRemote() {
			return false
		}
		_, err := os.Lstat(candidate)
		return err == nil
	}
	candidate := first
	for n := 2; taken(candidate); n++ {
		candidate = fmt.Sprintf("%s-%d", first, n)
	}
	return candidate
}

func (a *app) openSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.openWorktree(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) openSelectedWorktreeInTab() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || worktree.Current || a.openTab == nil {
		return
	}
	a.openTab(a.worktreeOpenPath(worktree.Path), openGitOnly)
}

func (a *app) selectedWorktreeValue() (repository.Worktree, bool) {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return repository.Worktree{}, false
	}
	return a.displayedWorktrees()[a.selectedWorktree], true
}

func (a *app) openSelectedWorktreeInEditor() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing {
		return
	}
	if a.location.IsRemote() {
		a.openWorktree(worktree)
		return
	}
	a.launchEditor(worktree.Path, 0)
}

func (a *app) revealSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.location.IsRemote() {
		return
	}
	revealCodeItemInFolder(worktree.Path)
}

func (a *app) openSelectedWorktreeTerminal() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok {
		return
	}
	a.openWorktreeTerminal(worktree)
}

// openWorktreeTerminal starts a shell in the worktree's folder.
func (a *app) openWorktreeTerminal(worktree repository.Worktree) {
	if worktree.Missing {
		return
	}
	if worktree.Current {
		a.openTerminal()
		return
	}
	// A local worktree's shell opens in this page's own dock, started in the
	// worktree's folder: no tab is opened for it.
	if !a.location.IsRemote() {
		a.openTerminalIn(worktree.Path)
		return
	}
	// A shell on another remote folder needs that folder's own tab.
	if a.openTerminalTab != nil {
		a.openTerminalTab(a.worktreeOpenPath(worktree.Path))
		return
	}
	a.openWorktree(worktree)
}

func (a *app) openSelectedWorktreeSystemTerminal() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.location.IsRemote() {
		return
	}
	a.openWorktreeSystemTerminal(worktree)
}

func (a *app) openWorktreeSystemTerminal(worktree repository.Worktree) {
	if err := launchWorktreeTerminal(worktree.Path); err != nil {
		a.notify("error", "Could not open terminal", safeError(err))
	}
}

func (a *app) compareSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.StatusDeferred || strings.TrimSpace(worktree.Head) == "" {
		return
	}
	dirty := worktree.Staged+worktree.Modified+worktree.Untracked > 0
	reader, hasState := a.session.(worktreeStateSession)
	if !dirty || !hasState || worktree.Missing {
		a.startComparison("HEAD", worktree.Head, compareModeExact)
		return
	}
	// A worktree with uncommitted work differs from here by more than its HEAD,
	// so it is compared as it stands: its commit plus that work.
	session := reader
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		state, err := session.WorktreeStateCommit(ctx, worktree.Path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			a.startComparison("HEAD", state, compareModeExact)
		})
	}()
}

type worktreeStateSession interface {
	WorktreeStateCommit(context.Context, string) (string, error)
}

func (a *app) fetchSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.actionBusy {
		return
	}
	a.beginRepositoryActionMessage(trf("Fetched %s", worktree.Name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).FetchWorktree(ctx, worktree.Path)
		}, nil)
}

func (a *app) confirmPullSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.actionBusy {
		return
	}
	a.confirmAttention("Pull Worktree", worktree.Name,
		"This fast-forwards the selected worktree and changes its checked-out files. Review its local changes first.", func() {
			a.beginRepositoryActionMessage(trf("Pulled %s", worktree.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).PullWorktree(ctx, worktree.Path)
				}, nil)
		})
}

// openWorktree opens a worktree in a tab of its own, beside the one showing the
// repository: it never replaces what this tab shows. Only a window with no tabs
// to open into falls back to loading it in place.
func (a *app) openWorktree(worktree repository.Worktree) {
	if worktree.Missing {
		return
	}
	if a.openTab != nil {
		a.openTab(a.worktreeOpenPath(worktree.Path), openGitOnly)
		return
	}
	a.path = a.worktreeOpenPath(worktree.Path)
	a.beginOpen()
}

// openMainWorktree opens the main worktree, given by its path, in a tab of its
// own, or shows the tab it already has.
func (a *app) openMainWorktree(root string) {
	if root == "" || a.actionBusy {
		return
	}
	a.openWorktree(repository.Worktree{Path: root})
}

// worktreeOpenPath keeps a linked worktree on the source repository's host.
// Snapshot worktree paths are native POSIX paths for SSH repositories, not
// local paths to pass back to the opener.
func (a *app) worktreeOpenPath(worktreePath string) string {
	if !a.location.IsRemote() {
		return worktreePath
	}
	location := a.location
	location.Root = path.Clean(worktreePath)
	return location.String()
}

func (a *app) confirmDeleteSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.confirmDeleteWorktree(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) confirmDeleteWorktree(worktree repository.Worktree) {
	a.confirmRemoveWorktree(worktree, false)
}

func (a *app) confirmForceDeleteSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.confirmRemoveWorktree(a.snapshot.Worktrees[a.selectedWorktree], true)
}

func (a *app) confirmRemoveWorktree(worktree repository.Worktree, force bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	if worktree.Current || worktree.Main {
		return
	}
	title := "Remove Worktree"
	detail := trf("Git will remove the checkout at %s. Uncommitted changes prevent removal.", worktree.Path)
	label := "Remove"
	if force {
		title = "Force Remove Worktree"
		detail = trf("Force removal deletes the checkout at %s even when it has uncommitted changes. This cannot be undone.", worktree.Path)
		label = "Force remove"
	}
	var offer *worktreeBranchDeletion
	request := confirmRequest{
		title:        title,
		message:      trf("Remove worktree %s?", worktree.Name),
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			remove, unmerged, branch := offer.delete && offer.checked, offer.unmerged, offer.branch
			var branches []string
			if remove {
				branches = []string{branch}
			}
			a.guardDeleteBranches(branches, func([]string) {
				a.beginRepositoryActionMessage(trf("Removed worktree %s", worktree.Name), "",
					func(ctx context.Context, session repository.Session) error {
						if err := requireWorktreeSession(session).DeleteWorktree(ctx, worktree.Path, force); err != nil {
							return err
						}
						if !remove {
							return nil
						}
						return requireBranchRemoteSession(session).DeleteBranch(ctx, branch, unmerged > 0)
					}, nil)
			})
		},
	}
	offer = a.offerBranchDeletion(&request, worktree.Branch)
	a.askConfirm(request)
}

func (a *app) toggleSelectedWorktreeLock() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.toggleWorktreeLock(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) toggleWorktreeLock(worktree repository.Worktree) {
	if a.actionBusy || a.session == nil || worktree.Main {
		return
	}
	if worktree.Locked {
		a.beginRepositoryActionMessage(trf("Unlocked worktree %s", worktree.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireWorktreeSession(session).UnlockWorktree(ctx, worktree.Path)
			}, nil)
		return
	}
	a.worktreeLockTarget = worktree.Path
	a.worktreeLockTargetName = worktree.Name
	a.worktreeLockReason = strings.TrimSpace(worktree.LockReason)
	if a.worktreeLockReason == "" {
		a.worktreeLockReason = "lazygitGo"
	}
	a.showWorktreeLockForm = true
}

func (a *app) beginLockWorktree() {
	path := strings.TrimSpace(a.worktreeLockTarget)
	name := a.worktreeLockTargetName
	reason := strings.TrimSpace(a.worktreeLockReason)
	if path == "" {
		return
	}
	a.beginRepositoryActionMessage(trf("Locked worktree %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).LockWorktree(ctx, path, reason)
		}, func() {
			a.showWorktreeLockForm = false
			a.worktreeLockTarget = ""
			a.worktreeLockTargetName = ""
			a.worktreeLockReason = ""
		})
}

func (a *app) repairWorktrees() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showWorktreeRepairForm = true
}

func splitWorktreePaths(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ';' })
}

func (a *app) beginRepairWorktrees() {
	paths := splitWorktreePaths(a.worktreeRepairPaths)
	a.beginRepositoryActionMessage(tr("Repaired worktree metadata"), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).RepairWorktrees(ctx, paths)
		}, func() {
			a.showWorktreeRepairForm = false
			a.worktreeRepairPaths = ""
		})
}

func (a *app) confirmPruneWorktrees() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showWorktreePruneForm = true
	a.beginWorktreePrunePreview()
}

func (a *app) beginWorktreePrunePreview() {
	if a.session == nil || a.worktreePruneLoading {
		return
	}
	a.worktreePruneToken++
	token, generation := a.worktreePruneToken, a.generation
	expire := strings.TrimSpace(a.worktreePruneExpire)
	session := a.session
	ctx := a.repositoryWork.Context()
	a.worktreePruneLoading = true
	a.worktreePrunePreview = nil
	a.worktreePruneError = ""
	go func() {
		defer a.recoverBackground()
		lines, err := requireWorktreeSession(session).PreviewPruneWorktrees(ctx, expire)
		a.update(func() {
			if token != a.worktreePruneToken || generation != a.generation || !a.showWorktreePruneForm {
				return
			}
			a.worktreePruneLoading = false
			if err != nil {
				a.worktreePruneError = safeError(err)
				return
			}
			a.worktreePrunePreview = lines
		})
	}()
}

func (a *app) beginPruneWorktrees() {
	if a.actionBusy || a.session == nil || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0 {
		return
	}
	expire := strings.TrimSpace(a.worktreePruneExpire)
	recordCount := len(a.worktreePrunePreview)
	expiration := expire
	if expiration == "" {
		expiration = tr("Git's default expiration")
	}
	a.askConfirm(confirmRequest{
		title:        "Prune Worktrees",
		message:      "Permanently prune the previewed stale worktree records?",
		detail:       trf("Git will remove %d administrative record%s using expiration %q. This does not delete valid worktrees or their files.", recordCount, pluralS(recordCount), expiration),
		confirmLabel: "Prune",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Pruned stale worktree records"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).PruneWorktrees(ctx, expire)
				}, func() {
					a.showWorktreePruneForm = false
					a.worktreePrunePreview = nil
					a.worktreePruneError = ""
				})
		},
	})
}

func (a *app) openSelectedWorktreeMoveForm() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	worktree := a.snapshot.Worktrees[a.selectedWorktree]
	if worktree.Main || worktree.Current || worktree.Missing {
		return
	}
	a.worktreeMovePath = worktree.Path
	a.worktreeMoveForce = false
	a.showWorktreeMoveForm = true
}

func (a *app) beginMoveWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	worktree := a.snapshot.Worktrees[a.selectedWorktree]
	newPath := strings.TrimSpace(a.worktreeMovePath)
	force := a.worktreeMoveForce
	a.beginRepositoryActionMessage(trf("Moved worktree %s", worktree.Name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).MoveWorktree(ctx, worktree.Path, newPath, force)
		}, func() {
			a.showWorktreeMoveForm = false
			a.worktreeMovePath = ""
			a.selectedWorktree = selectedWorktreeIndex(a.snapshot.Worktrees, newPath)
			a.syncWorktreeRow()
		})
}

func (a *app) visibleWorktrees() []int {
	worktrees := a.displayedWorktrees()
	rows := filteredSourceRows(len(worktrees), a.worktreeFilter, func(source int) string {
		worktree := worktrees[source]
		return strings.Join([]string{worktree.Name, worktree.Path, worktree.Branch, worktree.Head}, "\x00")
	})
	if a.worktreeFilterState.applied.active() {
		rows = slicesKeep(rows, func(source int) bool {
			return worktreePasses(worktrees[source], a.worktreeFilterState.applied)
		})
	}
	// The main worktree is the root of the others: it stays at the top, however
	// the list is searched or filtered. The rest keep their order.
	slices.SortStableFunc(rows, func(x, y int) int {
		return cmp.Compare(boolRank(!worktrees[x].Main), boolRank(!worktrees[y].Main))
	})
	return rows
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *app) selectWorktreeRow(row int) {
	selectFilteredRow(a.visibleWorktrees(), row, &a.selectedWorktreeRow, &a.selectedWorktree)
}

func (a *app) syncWorktreeRow() {
	syncFilteredRow(a.visibleWorktrees(), &a.selectedWorktreeRow, &a.selectedWorktree)
}

// worktreeRowMenu is the right-click menu for a linked-worktree row.
func (a *app) worktreeRowMenu(m *ui.Menu, at int, services uiServices) {
	worktree, ok := sourceRow(a.visibleWorktrees(), a.displayedWorktrees(), at)
	if !ok {
		return
	}
	if !worktree.Current && !worktree.Missing {
		m.Item(tr("Open worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyO)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.openWorktree(worktree)
		}))
	}
	if !worktree.Missing {
		m.Item(tr("Open in editor")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.openSelectedWorktreeInEditor()
		}))
		m.Item(tr("Open worktree terminal")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.openSelectedWorktreeTerminal()
		}))
		if !a.location.IsRemote() {
			m.Item(tr("Open system terminal here")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectWorktreeRow(at)
				a.openSelectedWorktreeSystemTerminal()
			}))
		}
		if !a.location.IsRemote() {
			m.Item(tr("Show in file manager")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectWorktreeRow(at)
				a.revealSelectedWorktree()
			}))
		}
	}
	m.Separator()
	m.Item(tr("Copy path")).OnClick(handler(func() {
		a.notifyCopied(services, "worktree path", worktree.Path)
	}))
	if !worktree.Main {
		label := "Lock worktree"
		if worktree.Locked {
			label = "Unlock worktree"
		}
		m.Item(tr(label)).Shortcut(a.menuKey("Worktrees", 0, ui.KeyL)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.toggleWorktreeLock(worktree)
		}))
	}
	if !worktree.Missing {
		m.Separator()
		m.Item(tr("Edit sparse checkout folders…")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.openWorktreeSparseForm(worktree)
		}))
		m.Item(tr("Compare with current worktree")).Disabled(a.actionBusy || worktree.StatusDeferred).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.compareSelectedWorktree()
		}))
		if _, ok := a.worktreeMergeBranch(worktree); ok {
			m.Item(tr("Merge into current")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectWorktreeRow(at)
				a.confirmMergeWorktree(worktree)
			}))
		}
		m.Item(tr("Fetch worktree")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.fetchSelectedWorktree()
		}))
		m.Item(tr("Pull worktree")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.confirmPullSelectedWorktree()
		}))
	}
	if !worktree.Current && !worktree.Main {
		m.Separator()
		if !worktree.Missing {
			m.Item(tr("Move worktree")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectWorktreeRow(at)
				a.openSelectedWorktreeMoveForm()
			}))
		}
		m.Item(tr("Remove worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.confirmDeleteWorktree(worktree)
		}))
		m.Item(tr("Force remove worktree")).Shortcut(a.menuKey("Worktrees", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.confirmRemoveWorktree(worktree, true)
		}))
	}
	// A new worktree starting where this one is. Any worktree can make one:
	// they all share the repository.
	m.Separator()
	m.Item(tr("New worktree from here")).Disabled(a.actionBusy || worktree.Missing || (worktree.Branch == "" && worktree.Head == "")).
		OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.beginWorktreeFrom(worktree)
		}))
	m.Item(tr("New temporary worktree")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.beginTemporaryWorktree()
	}))
	m.Item(tr("Repair worktree metadata")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.repairWorktrees()
	}))
	m.Item(tr("Prune stale worktree records")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmPruneWorktrees()
	}))
}

func (a *app) worktreeFormModal() {
	a.repositoryFormModal(&a.showWorktreeForm, 680, "Create Worktree",
		"Check out another branch beside this repository.", worktreesIcon, func() {
			busy := func() bool { return a.actionBusy }
			invalid := func() bool {
				return strings.TrimSpace(a.worktreePath) == "" ||
					(!a.worktreeOrphan && !a.worktreeGuessRemote && strings.TrimSpace(a.worktreeBase) == "") ||
					(a.worktreeOrphan && strings.TrimSpace(a.worktreeBranch) == "")
			}
			// Enter in a text field creates the worktree.
			submit := handler(func() {
				if !a.actionBusy && !invalid() {
					a.beginCreateWorktree()
				}
			})
			field := func(value *string, label, placeholder string) ui.Element {
				input := textInput(bind(value)).Placeholder(tr(placeholder))
				input.OnSubmit(safeEvent0(submit))
				return recordedField(input.Element).Label(tr(label))
			}
			// described puts a control under its name and what it is for.
			described := func(label, hint string, control func()) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
					ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					control()
				})
			}
			check := func(value *bool, label, hint string, disabled func() bool) {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
					box := recordedInput(ui.Checkbox(bind(value), tr(label)))
					if disabled != nil {
						box.Disabled(liveBool(disabled))
					}
					ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 0, 0, 24))
				})
			}
			pair := func(content func()) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(14)).Children(content)
			}
			ui.ScrollView().Style(s.MaxHeight(640), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true), s.Padding(0, 14, 0, 0)).Children(func() {
					described("Folder", "Where the worktree's files are created.", func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							field(&a.worktreePath, "Worktree path", "/path/to/worktree").AutoFocus().Style(s.Grow(1))
							navButton(tr("Use suggested path")).OnClick(handler(func() { a.worktreePath = a.suggestedWorktreePath() }))
						})
					})
					ui.Show(live(func() bool { return !a.worktreeOrphan && !a.worktreeGuessRemote }), func() {
						if strings.TrimSpace(a.worktreeBase) == "" {
							a.worktreeBase = "HEAD"
						}
						described("Base ref", "The branch, tag or commit the worktree starts from. Type to search.", func() {
							a.refPicker("Base ref", &a.worktreeBase)
						})
					})
					ui.Show(live(func() bool { return !a.worktreeDetach && !a.worktreeTemporary }), func() {
						described("New branch (optional)", "Creates this branch at the base ref. Leave empty to use the base ref itself.", func() {
							field(&a.worktreeBranch, "New branch (optional)", "feature/my-work")
						})
					})
					a.worktreeSetupFields(described)
					ui.Divider()
					ui.Row().Children(func() {
						navButton(tr("Advanced options")).Label(tr("Advanced options")).
							OnClick(handler(func() { a.worktreeAdvanced = !a.worktreeAdvanced }))
					})
				})
				ui.Show(live(func() bool { return a.worktreeAdvanced }), func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true), s.Padding(12, 14, 0, 0)).Children(func() {
						pair(func() {
							check(&a.worktreeTemporary, "Temporary detached worktree", "A throwaway checkout on no branch. The suggested folder name starts with tmp-.", nil)
							check(&a.worktreeDetach, "Detached HEAD", "Check out the commit without a branch.", func() bool { return a.worktreeTemporary || a.worktreeOrphan })
						})
						pair(func() {
							check(&a.worktreeOrphan, "Orphan branch", "Start a new branch with no history and no files.", func() bool { return a.worktreeTemporary || a.worktreeDetach })
							check(&a.worktreeGuessRemote, "Guess remote branch", "Start from the remote branch named like the folder, instead of the base ref.", func() bool { return a.worktreeOrphan })
						})
						pair(func() {
							check(&a.worktreeTrack, "Track base branch", "Pull from the base branch and compare with it.", func() bool { return a.worktreeDetach || a.worktreeTemporary || a.worktreeOrphan })
							check(&a.worktreeNoCheckout, "Do not checkout files", "Create the worktree without writing any files into it.", nil)
						})
						pair(func() {
							check(&a.worktreeLock, "Lock after creation", "Keep Git from pruning or removing it, for example on a removable drive.", nil)
							check(&a.worktreeForce, "Override Git safeguards", "Create it even if Git refuses, such as for a branch checked out elsewhere.", nil)
						})
						ui.Show(live(func() bool { return a.worktreeLock }), func() {
							field(&a.worktreeLockReason, "Lock reason", "Portable drive or long-running task")
						})
						ui.Divider()
						described("Sparse checkout paths (optional)", "Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.", func() {
							textArea(bind(&a.worktreeSparsePaths)).Placeholder(tr("One folder per line, for example:\nsrc/server\ndocs/api")).
								Lines(3, 6).Label(tr("Sparse checkout paths (optional)")).Style(s.MinHeight(0))
						})
					})
				})
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(busy)).
					OnClick(handler(func() { a.showWorktreeForm = false }))
				navPrimaryButton(tr("Create")).Label(tr("Create worktree")).Disabled(liveBool(func() bool { return a.actionBusy || invalid() })).
					OnClick(safeEvent0(submit))
			})
		})
}

func (a *app) worktreeMoveFormModal() {
	a.repositoryFormModal(&a.showWorktreeMoveForm, 600, "Move Worktree",
		"Move the linked checkout and update Git's administrative metadata.", worktreesIcon, func() {
			input := textInput(bind(&a.worktreeMovePath)).Placeholder(tr("/new/path/to/worktree"))
			input.OnSubmit(handler(func() {
				if !a.actionBusy && strings.TrimSpace(a.worktreeMovePath) != "" {
					a.beginMoveWorktree()
				}
			}))
			recordedField(input.Element).Label(tr("New worktree path")).AutoFocus()
			recordedInput(ui.Checkbox(bind(&a.worktreeMoveForce), tr("Override locked or stale destination safeguards")))
			a.worktreeFormButtons(&a.showWorktreeMoveForm, "Move",
				func() bool { return a.actionBusy || strings.TrimSpace(a.worktreeMovePath) == "" }, a.beginMoveWorktree)
		})
}

// worktreeFormButtons are the Cancel and confirm buttons of a worktree dialog.
func (a *app) worktreeFormButtons(open *bool, confirm string, disabled func() bool, run func()) {
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { *open = false }))
		confirmOrDanger(tr(confirm), confirm == "Prune").Disabled(liveBool(disabled)).OnClick(handler(run))
	})
}

func (a *app) worktreeLockFormModal() {
	a.repositoryFormModal(&a.showWorktreeLockForm, 560, "Lock Worktree",
		"Protect this worktree from pruning, moving, or removal.", worktreesIcon, func() {
			input := textInput(bind(&a.worktreeLockReason)).Placeholder(tr("Portable drive or long-running task"))
			input.OnSubmit(handler(func() {
				if !a.actionBusy {
					a.beginLockWorktree()
				}
			}))
			recordedField(input.Element).Label(tr("Lock reason")).AutoFocus()
			a.worktreeFormButtons(&a.showWorktreeLockForm, "Lock",
				func() bool { return a.actionBusy }, a.beginLockWorktree)
		})
}

func (a *app) worktreeRepairFormModal() {
	a.repositoryFormModal(&a.showWorktreeRepairForm, 620, "Repair Worktrees",
		"Repair links after the main repository or linked checkouts were moved.", worktreesIcon, func() {
			textArea(bind(&a.worktreeRepairPaths)).Label(tr("Moved worktree paths (optional)"))
			ui.Text(tr("Enter one new path per line. Leave empty for automatic repair.")).Style(s.TextColor(s.Palette.TextMuted))
			a.worktreeFormButtons(&a.showWorktreeRepairForm, "Repair",
				func() bool { return a.actionBusy }, a.beginRepairWorktrees)
		})
}

func (a *app) worktreePruneFormModal() {
	a.repositoryFormModal(&a.showWorktreePruneForm, 680, "Prune Worktrees",
		"Preview stale administrative records before removing them.", worktreesIcon, func() {
			// Every way of closing the dialog retires a preview still being read.
			ui.OnCleanup(safeEvent0(func() { a.worktreePruneToken++ }))
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				input := textInput(bind(&a.worktreePruneExpire)).Placeholder(tr("now, 30.days.ago, or never"))
				input.OnSubmit(handler(func() {
					if !a.worktreePruneLoading {
						a.beginWorktreePrunePreview()
					}
				}))
				recordedField(input.Element).Label(tr("Only records older than")).Style(s.Grow(1))
				navButton(tr("Refresh preview")).Disabled(liveBool(func() bool { return a.worktreePruneLoading })).
					OnClick(handler(a.beginWorktreePrunePreview))
			})
			type preview struct {
				loading      bool
				err, records string
			}
			ui.DynamicOn(live(func() preview {
				return preview{a.worktreePruneLoading, a.worktreePruneError, strings.Join(a.worktreePrunePreview, "\n")}
			}), func(now preview) {
				switch {
				case now.loading:
					ui.Text(tr("Inspecting stale worktree records…")).Style(s.TextColor(s.Palette.TextMuted))
				case now.err != "":
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
				case now.records == "":
					ui.Text(tr("No stale worktree records match this expiration.")).Style(s.TextColor(s.Palette.TextMuted))
				default:
					ui.ScrollView().Style(s.MaxHeight(220), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							for _, line := range strings.Split(now.records, "\n") {
								ui.Text(line).Selectable()
							}
						})
					})
				}
			})
			a.worktreeFormButtons(&a.showWorktreePruneForm, "Prune", func() bool {
				return a.actionBusy || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0
			}, a.beginPruneWorktrees)
		})
}

func (a *app) worktreesView() {
	ui.Watch(uiRevision().Get, func(_, _ int) { a.requestWorktreeStatuses("", false) })
	a.requestWorktreeStatuses("", false)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(a.sideListWidth(), &a.workspacePaneCollapsed[sectionWorktrees],
			"Expand list pane", a.worktreeListPane, a.worktreeDetailPane)
	})
}

func (a *app) worktreeListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		paneHeader(worktreesIcon, "Linked worktrees", []headerAction{
			refreshAction(a.repositoryRefresh("Refresh worktrees", "Read the worktrees again (F5)"), 2),
			buttonAction("New worktree", "Check out another branch beside this one", plusIcon, 14, 3, 1,
				func() bool { return a.actionBusy }, func() {
					a.loadWorktreeSetup()
					a.showWorktreeForm = true
					a.worktreeOpenAfter = false
					a.worktreeBase = "HEAD"
				}),
			a.listFilterAction(&a.worktreeFilterState, a.worktreeFilterSpec()),
		}, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionWorktrees], "Collapse list pane") })
		a.listFilterChip(&a.worktreeFilterState, a.worktreeFilterSpec())
		ui.Show(live(func() bool { return len(a.snapshot.Worktrees) == 0 }), func() {
			a.emptyList(sectionWorktrees, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(worktreesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("No linked worktrees")).Style(s.TextColor(s.Palette.TextMuted))
				})
			})
		}, a.worktreeListRows)
	})
}

func (a *app) worktreeListRows() {
	listSearchField(&a.sectionSearch[sectionWorktrees], &a.worktreeFilter,
		"Search worktrees", "Filter by name, path, branch, or commit",
		func() (int, int) { return len(a.visibleWorktrees()), len(a.snapshot.Worktrees) },
		func() { a.selectWorktreeRow(0) })
	ui.Watch(uiRevision().Get, func(_, _ int) {
		// The list follows the chosen item as its rows move, and takes the
		// first one when a search or a filter hides it.
		row, source := a.selectedWorktreeRow, a.selectedWorktree
		syncFilteredRow(a.visibleWorktrees(), &a.selectedWorktreeRow, &a.selectedWorktree)
		if a.selectedWorktreeRow != row || a.selectedWorktree != source {
			redraw()
		}
	})
	// Filters on a worktree's state wait for the state to be read.
	empty := live(func() string {
		if len(a.visibleWorktrees()) > 0 {
			return ""
		}
		if a.worktreeFilterState.applied.requiresWorktreeStatus() {
			for _, w := range a.displayedWorktrees() {
				if w.StatusDeferred {
					return a.deferredWorktreeStatusLabel()
				}
			}
		}
		return "No worktrees match this search"
	})
	ui.DynamicOn(empty, func(message string) {
		if message != "" {
			listSearchEmpty(message)
			return
		}
		a.worktreeList.Chosen = a.selectWorktreeRow
		list := a.keyboardList(&a.worktreeList, func() []repository.Worktree {
			all := a.displayedWorktrees()
			rows := a.visibleWorktrees()
			items := make([]repository.Worktree, 0, len(rows))
			for row := range rows {
				if worktree, ok := sourceRow(rows, all, row); ok {
					items = append(items, worktree)
				}
			}
			return items
		}, func(worktree repository.Worktree) repository.Worktree { return worktree },
			func(worktree repository.Worktree, row ui.ListRow) {
				services := currentServices()
				a.worktreeRow(row, worktree).ObserveInput(a.rightClickChooses(handler(func() {
					if a.selectedWorktreeRow != row.Index() {
						a.selectWorktreeRow(row.Index())
					}
				})))
				row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
					a.worktreeRowMenu(m, row.Index(), services)
					redraw()
				}))
			})
		list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
	})
}

func (a *app) worktreeDetailPane() {
	// The panes at its bottom carry the padding there (collapsiblePaneSplitInCard).
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(14), s.Padding(16, 16, 0, 16))).Children(func() {
		type chosen struct {
			ok       bool
			worktree repository.Worktree
		}
		ui.DynamicOn(live(func() chosen {
			all := a.displayedWorktrees()
			if a.selectedWorktree < 0 || a.selectedWorktree >= len(all) {
				return chosen{}
			}
			return chosen{true, all[a.selectedWorktree]}
		}), func(now chosen) {
			if !now.ok {
				a.emptyRegion("empty-worktree", tr("Select a worktree"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).
					Children(func() {
						ui.Text(tr("Select a worktree")).Style(s.TextColor(s.Palette.TextMuted))
					})
				return
			}
			a.worktreeDetail(now.worktree)
		})
	})
}

// worktreeMark is the square at the left of a worktree: green for the one open,
// the accent for the others, red for one whose folder is gone.
// mainWorktreeTip says what "Main" means here, as a branch may be called main too.
const mainWorktreeTip = "The main worktree: the folder that holds the repository's .git, which the other worktrees share. This is not about a branch named main."

func worktreeMark(worktree repository.Worktree, size float32, selected bool) {
	glyph, strength := s.Palette.Accent, float32(0.14)
	switch {
	case worktree.Missing:
		glyph, strength = s.Palette.Danger, 0.16
	case worktree.Current:
		glyph, strength = s.Palette.Success, 0.18
	}
	// The folder Git itself lives in wears a house, the others the stack, so
	// the root can be told from the checkouts around it at a glance.
	icon := worktreesIcon
	if worktree.Main {
		icon = homeIcon
	}
	mark := ui.Box().Style(s.Width(size), s.Height(size), cornerRadius(size/4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		themed(func(t *ui.Theme) s.Attr { return s.Background(tintOnRow(t, glyph, strength, selected)) }))
	if worktree.Main {
		mark.Tooltip(tr(mainWorktreeTip))
	}
	mark.Children(func() {
		ui.Icon(icon).Style(s.FontSize(size*0.55), s.TextColor(glyph))
	})
}

// worktreeRow is one worktree of the list: its mark, its name over the branch it
// has out, and the state that needs a glance at the right.
func (a *app) worktreeRow(row ui.ListRow, worktree repository.Worktree) ui.Element {
	element := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Overflow(s.Clip),
		themed(func(t *ui.Theme) s.Attr { return s.Padding(8, 8+scrollbarGutter(t), 8, 8) }))
	muted := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	element.Children(func() {
		ui.DynamicOn(row.Selected, func(selected bool) { worktreeMark(worktree, 28, selected) })
		ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Text(worktree.Name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(worktree.Name)
			where := worktree.Branch
			if where == "" {
				where = trf("Detached at %s", worktree.Head)
			}
			ui.Text(where).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(where)
		})
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if worktree.Main {
				worktreeBadge(tr("Main"), s.Palette.TextMuted, false, row.Selected).Tooltip(tr(mainWorktreeTip))
			}
			if worktree.Current {
				worktreeBadge(tr("Current"), s.Palette.Accent, true, row.Selected)
			}
			if worktree.Locked {
				ui.Icon(lockIcon).Style(s.FontSize(13), muted).Tooltip(tr("Locked"))
			}
			if worktree.Prunable {
				worktreeBadge(tr("Stale"), s.Palette.Warning, false, row.Selected)
			}
			if worktree.StatusDeferred {
				// While the status is being read the row says nothing: the details
				// show it as soon as it arrives. Only a read that failed is told.
				ui.Show(live(func() bool { return !a.worktreeStatusReading() }), func() {
					worktreeBadge(live(a.deferredWorktreeStatusLabel), s.Palette.TextMuted, false, row.Selected)
				})
				return
			}
			if dirty := worktree.Staged + worktree.Modified + worktree.Untracked; dirty > 0 {
				worktreeBadge(trf("%d changes", dirty), s.Palette.Warning, false, row.Selected)
			}
			if worktree.Ahead > 0 {
				worktreeBadge(trf("↑%d", worktree.Ahead), s.Palette.Success, false, row.Selected)
			}
			if worktree.Behind > 0 {
				worktreeBadge(trf("↓%d", worktree.Behind), s.Palette.Accent, false, row.Selected)
			}
		})
	})
	return element
}

// worktreeBadgeHeight is the one height of every badge on a worktree's row.
const worktreeBadgeHeight float32 = 18

// worktreeBadge is a state badge of a worktree's row. They all share one height
// and shape and differ in tone: a tinted fill and the tone's own text, which on
// the chosen row, filled with the accent, become a soft white with the row's own text.
func worktreeBadge[V ui.StringValue](text V, tone s.Color, bold bool, selected func() bool) ui.Element {
	badge := ui.Row().Style(s.Height(worktreeBadgeHeight), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center),
		s.NoShrink(true), cornerRadius(999))
	badge.Style(themed(func(t *ui.Theme) s.Attr {
		c := t.Resolve(tone)
		if selected != nil && selected() {
			// The chosen row is filled with the accent, so the badge sits on a
			// backing that suits the theme and keeps its own colour.
			return s.Of(s.Background(wbOnAccent(t)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.5)))
		}
		return s.Of(s.Background(c.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.35)))
	}))
	badge.Children(func() {
		label := ui.Text(text).Style(smallText(2), s.SingleLine(true), themed(func(t *ui.Theme) s.Attr {
			if selected != nil && selected() && tone == s.Palette.TextMuted {
				// A grey would sink into the backing; the plain text colour reads.
				return s.TextColor(t.Text)
			}
			return s.TextColor(t.Resolve(tone))
		}))
		if bold {
			label.Style(s.FontWeight(s.Bold))
		}
	})
	return badge
}

// worktreeDetail is the right-hand card: what the worktree is, the actions on
// it, what is going on inside it, and the upkeep of all of them.
func (a *app) worktreeDetail(worktree repository.Worktree) {
	services := currentServices()
	busy := func() bool { return a.actionBusy }
	unavailable := func() bool { return a.actionBusy || worktree.Missing }
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		worktreeMark(worktree, 34, false)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			title := ui.Text(worktree.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).
				Tooltip(worktree.Name)
			// The title is text worth taking: a double click copies it.
			title.OnPointer(safeEvent(onDoubleClick(func() { a.notifyCopied(services, "title", worktree.Name) })))
			// The path is one chip that copies itself, as the status bar's is. A row
			// around it keeps it as wide as its path, at the start of the line.
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Start)).Children(func() {
				chip := pathChipButton().Style(s.Shrink(1), s.Justify(s.Start)).Label(tr("Copy worktree path")).
					Tooltip(worktree.Path + "\n" + tr("Copy worktree path"))
				chip.OnClick(handler(func() { a.notifyCopied(services, "worktree path", worktree.Path) }))
				chip.Children(func() {
					ui.Icon(folderIcon).Style(s.FontSize(12), s.NoShrink(true), s.TextColor(s.Palette.Accent))
					ui.Text(worktree.Path).Style(s.TextColor(s.Palette.Text), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
					ui.Icon(copyIcon).Style(s.FontSize(11), s.NoShrink(true), s.TextColor(s.Palette.Text))
				})
			})
		})
		// The state sits at the right of the title, not on a row of its own.
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if worktree.Current {
				worktreeBadge(tr("Current"), s.Palette.Accent, true, nil)
			}
			if worktree.Main {
				worktreeBadge(tr("Main worktree"), s.Palette.TextMuted, false, nil)
			}
			if worktree.Locked {
				worktreeBadge(tr("Locked"), s.Palette.Warning, false, nil)
			}
			if worktree.Prunable {
				worktreeBadge(tr("Stale"), s.Palette.Warning, false, nil)
			}
			if worktree.Missing {
				worktreeBadge(tr("Missing"), s.Palette.Danger, false, nil)
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if !worktree.Current && !worktree.Missing {
			iconTextButtonState("Open worktree", "Open this worktree in a new lazygitGo tab, or focus its existing tab (O)", folderOpenIcon,
				true, busy, a.openSelectedWorktree)
			toolbarSeparator()
		}
		iconButton("Open worktree in editor", "Open this worktree in your editor", editIcon, unavailable, a.openSelectedWorktreeInEditor)
		iconButton("Open worktree terminal", "Open a terminal in this worktree", terminalIcon, unavailable, a.openSelectedWorktreeTerminal)
		if !worktree.Current {
			iconButton("Compare worktree", "Compare the current worktree with this worktree, including its uncommitted changes", compareIcon,
				func() bool { return a.actionBusy || worktree.StatusDeferred || worktree.Head == "" }, a.compareSelectedWorktree)
		}
		if _, ok := a.worktreeMergeBranch(worktree); ok {
			iconButton("Merge into current", "Merge this worktree's branch into the one checked out here", mergeIcon, busy,
				func() { a.confirmMergeWorktree(worktree) })
		}
		iconButton("New worktree from here", "Make a new worktree starting at what this one has out", plusIcon,
			func() bool { return a.actionBusy || worktree.Missing || (worktree.Branch == "" && worktree.Head == "") },
			func() { a.beginWorktreeFrom(worktree) })
		if !worktree.Current && !worktree.Main && !worktree.Missing {
			iconButton("Move worktree", "Move this worktree to another path", moveWorktreeIcon, busy, a.openSelectedWorktreeMoveForm)
		}
		if !worktree.Main {
			toolbarSeparator()
			lockLabel, lockTooltip, lockGlyph := "Lock worktree", "Protect this worktree from pruning, moving, or removal (L)", lockIcon
			if worktree.Locked {
				lockLabel, lockTooltip, lockGlyph = "Unlock worktree", "Allow this worktree to be pruned, moved, or removed (L)", unlockIcon
			}
			iconButton(lockLabel, lockTooltip, lockGlyph, busy, a.toggleSelectedWorktreeLock)
		}
		if !worktree.Current && !worktree.Main {
			iconButton("Remove worktree", "Remove this worktree after confirmation (D)", trashIcon, busy, a.confirmDeleteSelectedWorktree)
		}
	})
	notice := func(text string, color s.Color) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Background(color.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(color.Alpha(0.35)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
			Children(func() {
				ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
				ui.Text(text).Style(s.Grow(1), s.MinWidth(0))
			})
	}
	reasonOr := func(reason, fallback string) string {
		if reason = strings.TrimSpace(reason); reason != "" {
			return reason
		}
		return tr(fallback)
	}
	if worktree.Missing {
		notice(tr("The worktree path is missing."), s.Palette.Danger)
	}
	if worktree.Locked {
		notice(trf("Locked: %s", reasonOr(worktree.LockReason, "No reason provided")), s.Palette.Warning)
	}
	if worktree.Prunable {
		notice(trf("Prunable: %s", reasonOr(worktree.PruneReason, "The administrative record is stale")), s.Palette.Warning)
	}
	if worktree.OperationLive {
		notice(tr("A rebase or bisect is active in this worktree."), s.Palette.Warning)
	}
	// Where it is and what it last did, on one quiet line: the changes below are
	// what the page is about.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		where := worktree.Branch
		if where == "" {
			where = trf("Detached at %s", worktree.Head)
		}
		ui.Text(where).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.NoShrink(true), s.MaxWidth(s.Percent(40))).
			Tooltip(where)
		if worktree.Ahead > 0 || worktree.Behind > 0 {
			ui.Text(fmt.Sprintf("↑%d ↓%d", worktree.Ahead, worktree.Behind)).Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		if worktree.LastSubject != "" {
			ui.Text(live(func() string {
				last := worktree.LastSubject
				if worktree.LastCommitAt > 0 {
					last += " · " + relTime(worktree.LastCommitAt)
				}
				return "· " + last
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).
				Tooltip(worktree.LastSubject)
		} else {
			ui.Spacer().Style(s.Grow(1))
		}
		// What the folder takes on disk: its files, the repository's own data too
		// for the main worktree, whose .git holds the history all of them share.
		if !worktree.Missing {
			tip := tr("Disk space used by the files in this worktree")
			if worktree.Main {
				tip = tr("Disk space used by this folder, including the repository's .git that every worktree shares")
			}
			ui.Text(live(func() string { trackUI(); return a.worktreeSizeText(worktree.Path) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.NoShrink(true), s.Font(a.settings.BufferFont)).Tooltip(tip)
		}
	})
	// The branch line above is about the worktree; the commits and changes below
	// are what is in it. A rule between them says where one stops and the other starts.
	if !worktree.Missing {
		ui.Divider()
		a.worktreeCommitsPanes(worktree)
	}
}
