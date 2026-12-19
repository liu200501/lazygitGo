package app

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"

	"path"
	"path/filepath"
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
	options := repository.WorktreeCreateOptions{
		Path: path, Base: base, Branch: branch, Detach: detach,
		Force: a.worktreeForce, Track: a.worktreeTrack, GuessRemote: a.worktreeGuessRemote,
		Lock: a.worktreeLock, LockReason: a.worktreeLockReason,
		Orphan: a.worktreeOrphan, NoCheckout: a.worktreeNoCheckout,
		SparsePaths: splitWorktreePaths(a.worktreeSparsePaths),
	}
	a.beginRepositoryActionMessage(trf("Added worktree at %s", path), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).CreateWorktree(ctx, options)
		}, func() {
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
			a.showWorktreeForm = false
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

func (a *app) beginTemporaryWorktree() {
	a.worktreeBase = "HEAD"
	a.worktreeTemporary = true
	a.worktreeDetach = false
	a.worktreeOrphan = false
	a.worktreeBranch = ""
	a.worktreePath = a.suggestedWorktreePath()
	a.showWorktreeForm = true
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
	if !ok || worktree.Missing {
		return
	}
	if worktree.Current {
		a.openTerminal()
		return
	}
	if a.openTerminalTab != nil {
		a.openTerminalTab(a.worktreeOpenPath(worktree.Path))
		return
	}
	// Standalone local apps retain the system-terminal fallback due to no
	// owning tab. Remote opens keep their previous in-app behavior.
	if a.location.IsRemote() {
		a.openWorktree(worktree)
		return
	}
	a.openWorktreeSystemTerminal(worktree)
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
		a.openCompare()
		a.compare.from = "HEAD"
		a.compare.to = worktree.Head
		a.beginCompare()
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
			a.openCompare()
			a.compare.from = "HEAD"
			a.compare.to = state
			a.beginCompare()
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
	a.askConfirm(confirmRequest{
		title:        title,
		message:      trf("Remove worktree %s?", worktree.Name),
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Removed worktree %s", worktree.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).DeleteWorktree(ctx, worktree.Path, force)
				}, nil)
		},
	})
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
		confirmLabel: "Prune records",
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
	if !a.worktreeFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return worktreePasses(worktrees[source], a.worktreeFilterState.applied)
	})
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
		m.Item(tr("Compare with current worktree")).Disabled(a.actionBusy || worktree.StatusDeferred).OnClick(handler(func() {
			a.selectWorktreeRow(at)
			a.compareSelectedWorktree()
		}))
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
	// The upkeep of every worktree at once.
	m.Separator()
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
				input := ui.TextInput(bind(value)).Placeholder(tr(placeholder))
				input.OnSubmit(safeEvent0(submit))
				return recordedField(input.Element).Label(tr(label))
			}
			check := func(value *bool, label string, disabled func() bool) {
				box := recordedInput(ui.Checkbox(bind(value), tr(label)))
				if disabled != nil {
					box.Disabled(liveBool(disabled))
				}
			}
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				field(&a.worktreePath, "Worktree path", "/path/to/worktree").AutoFocus().Style(s.Grow(1))
				navButton(tr("Use suggested path")).OnClick(handler(func() { a.worktreePath = a.suggestedWorktreePath() }))
			})
			ui.DynamicOn(live(func() string {
				if a.worktreeOrphan || a.worktreeGuessRemote {
					return ""
				}
				return strings.Join(a.worktreeRefOptions(), "\x00")
			}), func(refs string) {
				if refs == "" {
					return
				}
				if strings.TrimSpace(a.worktreeBase) == "" {
					a.worktreeBase = "HEAD"
				}
				recordedInput(ui.Select(bind(&a.worktreeBase), strings.Split(refs, "\x00"))).Label(tr("Base ref"))
			})
			ui.Show(live(func() bool { return !a.worktreeDetach && !a.worktreeTemporary }), func() {
				field(&a.worktreeBranch, "New branch (optional)", "feature/my-work")
			})
			ui.Row().Style(s.Gap(14)).Children(func() {
				check(&a.worktreeTemporary, "Temporary detached worktree", nil)
				check(&a.worktreeDetach, "Detached HEAD", func() bool { return a.worktreeTemporary || a.worktreeOrphan })
				check(&a.worktreeOrphan, "Orphan branch", func() bool { return a.worktreeTemporary || a.worktreeDetach })
			})
			ui.Row().Style(s.Gap(14)).Children(func() {
				check(&a.worktreeGuessRemote, "Guess remote branch", func() bool { return a.worktreeOrphan })
				check(&a.worktreeTrack, "Track base branch", func() bool { return a.worktreeDetach || a.worktreeTemporary || a.worktreeOrphan })
				check(&a.worktreeNoCheckout, "Do not checkout files", nil)
			})
			ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
				check(&a.worktreeLock, "Lock after creation", nil)
				ui.Show(live(func() bool { return a.worktreeLock }), func() {
					field(&a.worktreeLockReason, "Lock reason", "Portable drive or long-running task").Style(s.Grow(1))
				})
				check(&a.worktreeForce, "Override Git safeguards", nil)
			})
			ui.TextArea(bind(&a.worktreeSparsePaths)).Placeholder(tr("Enter one repository-relative path per line")).
				Lines(2, 4).Label(tr("Sparse checkout paths (optional)")).Style(s.MinHeight(0))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(busy)).
					OnClick(handler(func() { a.showWorktreeForm = false }))
				navPrimaryButton(tr("Create worktree")).Disabled(liveBool(func() bool { return a.actionBusy || invalid() })).
					OnClick(safeEvent0(submit))
			})
		})
}

func (a *app) worktreeMoveFormModal() {
	a.repositoryFormModal(&a.showWorktreeMoveForm, 600, "Move Worktree",
		"Move the linked checkout and update Git's administrative metadata.", worktreesIcon, func() {
			input := ui.TextInput(bind(&a.worktreeMovePath)).Placeholder(tr("/new/path/to/worktree"))
			input.OnSubmit(handler(func() {
				if !a.actionBusy && strings.TrimSpace(a.worktreeMovePath) != "" {
					a.beginMoveWorktree()
				}
			}))
			recordedField(input.Element).Label(tr("New worktree path")).AutoFocus()
			recordedInput(ui.Checkbox(bind(&a.worktreeMoveForce), tr("Override locked or stale destination safeguards")))
			a.worktreeFormButtons(&a.showWorktreeMoveForm, "Move worktree",
				func() bool { return a.actionBusy || strings.TrimSpace(a.worktreeMovePath) == "" }, a.beginMoveWorktree)
		})
}

// worktreeFormButtons are the Cancel and confirm buttons of a worktree dialog.
func (a *app) worktreeFormButtons(open *bool, confirm string, disabled func() bool, run func()) {
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { *open = false }))
		navPrimaryButton(tr(confirm)).Disabled(liveBool(disabled)).OnClick(handler(run))
	})
}

func (a *app) worktreeLockFormModal() {
	a.repositoryFormModal(&a.showWorktreeLockForm, 560, "Lock Worktree",
		"Protect this worktree from pruning, moving, or removal.", worktreesIcon, func() {
			input := ui.TextInput(bind(&a.worktreeLockReason)).Placeholder(tr("Portable drive or long-running task"))
			input.OnSubmit(handler(func() {
				if !a.actionBusy {
					a.beginLockWorktree()
				}
			}))
			recordedField(input.Element).Label(tr("Lock reason")).AutoFocus()
			a.worktreeFormButtons(&a.showWorktreeLockForm, "Lock worktree",
				func() bool { return a.actionBusy }, a.beginLockWorktree)
		})
}

func (a *app) worktreeRepairFormModal() {
	a.repositoryFormModal(&a.showWorktreeRepairForm, 620, "Repair Worktrees",
		"Repair links after the main repository or linked checkouts were moved.", worktreesIcon, func() {
			ui.TextArea(bind(&a.worktreeRepairPaths)).Label(tr("Moved worktree paths (optional)"))
			ui.Text(tr("Enter one new path per line. Leave empty for automatic repair.")).Style(s.TextColor(s.Palette.TextMuted))
			a.worktreeFormButtons(&a.showWorktreeRepairForm, "Repair worktrees",
				func() bool { return a.actionBusy }, a.beginRepairWorktrees)
		})
}

func (a *app) worktreePruneFormModal() {
	a.repositoryFormModal(&a.showWorktreePruneForm, 680, "Prune Worktrees",
		"Preview stale administrative records before removing them.", worktreesIcon, func() {
			// Every way of closing the dialog retires a preview still being read.
			ui.OnCleanup(safeEvent0(func() { a.worktreePruneToken++ }))
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				input := ui.TextInput(bind(&a.worktreePruneExpire)).Placeholder(tr("now, 30.days.ago, or never"))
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
			a.worktreeFormButtons(&a.showWorktreePruneForm, "Prune shown records", func() bool {
				return a.actionBusy || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0
			}, a.beginPruneWorktrees)
		})
}

func (a *app) worktreesView() {
	ui.Watch(uiRevision().Get, func(_, _ int) { a.requestWorktreeStatuses("", false) })
	a.requestWorktreeStatuses("", false)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionWorktrees],
			"Expand list pane", a.worktreeListPane, a.worktreeDetailPane)
	})
}

func (a *app) worktreeListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		paneTitleAction(worktreesIcon, "Linked worktrees",
			a.repositoryRefresh("Refresh worktrees", "Read the worktrees again (F5)"), "New worktree",
			"Check out another branch beside this one", func() bool { return a.actionBusy }, func() {
				a.showWorktreeForm = true
				a.worktreeBase = "HEAD"
			}, func() {
				a.listFilterButton(&a.worktreeFilterState, a.worktreeFilterSpec())
			}, func() {
				paneCollapseButton(&a.workspacePaneCollapsed[sectionWorktrees], "Collapse list pane")
			})
		a.listFilterChip(&a.worktreeFilterState, a.worktreeFilterSpec())
		ui.Show(live(func() bool { return len(a.snapshot.Worktrees) == 0 }), func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(worktreesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No linked worktrees")).Style(s.TextColor(s.Palette.TextMuted))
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
				row.Element().PopoverMenu(func(m *ui.Menu) {
					a.worktreeRowMenu(m, row.Index(), services)
					redraw()
				})
			})
		list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
	})
}

func (a *app) worktreeDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(14), s.Padding(16))).Children(func() {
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
func worktreeMark(worktree repository.Worktree, size float32, selected bool) {
	tint, glyph := s.Palette.Accent.Alpha(0.14), s.Palette.Accent
	switch {
	case worktree.Missing:
		tint, glyph = s.Palette.Danger.Alpha(0.16), s.Palette.Danger
	case worktree.Current:
		tint, glyph = s.Palette.Success.Alpha(0.18), s.Palette.Success
	}
	if selected {
		tint, glyph = s.Palette.AccentText.Alpha(0.2), s.Palette.AccentText
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Background(tint)).Children(func() {
		ui.Icon(worktreesIcon).Style(s.FontSize(size*0.55), s.TextColor(glyph))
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
			if worktree.Current {
				ui.DynamicOn(row.Selected, currentTabBadge)
			}
			if worktree.Locked {
				ui.Icon(lockIcon).Style(s.FontSize(13), muted).Tooltip(tr("Locked"))
			}
			if worktree.Prunable {
				rowBadge(tr("Stale"), row.Selected)
			}
			if worktree.StatusDeferred {
				rowBadge(live(a.deferredWorktreeStatusLabel), row.Selected)
				return
			}
			if dirty := worktree.Staged + worktree.Modified + worktree.Untracked; dirty > 0 {
				rowBadge(trf("%d changes", dirty), row.Selected)
			}
			if worktree.Ahead > 0 {
				rowBadge(trf("↑%d", worktree.Ahead), row.Selected)
			}
			if worktree.Behind > 0 {
				rowBadge(trf("↓%d", worktree.Behind), row.Selected)
			}
		})
	})
	return element
}

// currentTabBadge marks the worktree this tab has open, in the accent so it
// stands out from the state badges beside it.
func currentTabBadge(onSelected bool) {
	fill, text := s.Palette.Accent, s.Palette.AccentText
	if onSelected {
		fill, text = s.Palette.AccentText, s.Palette.Accent
	}
	ui.Row().Style(themed(func(t *ui.Theme) s.Attr { return s.Padding(0, t.Space(1.5)) }), s.Radius(999), s.NoShrink(true),
		s.Background(fill)).Children(func() {
		ui.Text(tr("Current")).Style(smallText(2), s.FontWeight(s.Bold), s.TextColor(text), s.SingleLine(true))
	})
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
			ui.Text(worktree.Path).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).
				Tooltip(worktree.Path)
		})
		// The state sits at the right of the title, not on a row of its own.
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if worktree.Current {
				currentTabBadge(false)
			}
			if worktree.Main {
				ui.Badge(tr("Main worktree"))
			}
			if worktree.Locked {
				ui.Badge(tr("Locked"))
			}
			if worktree.Prunable {
				ui.Badge(tr("Stale"))
			}
			if worktree.Missing {
				ui.Badge(tr("Missing"))
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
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
		control := navButtonBase().Style(s.Padding(3), s.NoShrink(true)).Label(tr("Copy worktree path")).
			Tooltip(worktree.Path + "\n" + tr("Copy worktree path"))
		control.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted)) })
		control.OnClick(handler(func() { a.notifyCopied(services, "worktree path", worktree.Path) }))
	})
	// The branch line above is about the worktree; the changes below are what is
	// in it. A rule between them says where one stops and the other starts.
	if !worktree.Missing {
		ui.Divider()
		a.worktreeChangesPane(worktree)
	}
}
