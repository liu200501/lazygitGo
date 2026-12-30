package app

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

// workbenchDeleteItems adds the menu entries that delete the branch or remove
// the worktree a row stands for. A repository row has neither.
func (a *app) workbenchDeleteItems(m *ui.Menu, w *workbenchState, key workbenchKey) {
	switch key.kind {
	case wbBranch:
		repo, b, ok := w.branchAt(key)
		if !ok {
			return
		}
		repoPath, name, checkedOut := repo.Path, b.Name, b.WT >= 0
		m.Item(tr("Delete branch")).Danger().Disabled(a.confirm != nil || checkedOut).OnClick(handler(func() {
			a.confirmDeleteWorkbenchBranch(w, repoPath, name)
		}))
	case wbWorktree:
		repo, wt, ok := w.worktreeAt(key)
		if !ok || wt.Main || wt.Bare {
			return
		}
		repoPath, path, name := repo.Path, wt.Path, wt.Name()
		m.Item(tr("Remove worktree")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() {
			a.confirmRemoveWorkbenchWorktree(w, repoPath, path, name, false)
		}))
	}
}

// confirmDeleteWorkbenchBranch asks, then deletes a merged branch. One that is
// not merged asks again, naming what is lost, before it is force deleted.
func (a *app) confirmDeleteWorkbenchBranch(w *workbenchState, repoPath, name string) {
	a.askConfirm(confirmRequest{
		title:        "Delete Branch",
		message:      trf("Delete branch %s?", name),
		detail:       "A branch that is not merged will ask for one more confirmation before its commits are discarded.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.guardWorkbenchDelete(repoPath, name, func() { a.deleteWorkbenchBranch(w, repoPath, name, false) })
		},
	})
}

// guardWorkbenchDelete runs the pre-delete-branch hooks for a branch of a
// repository that is not the open one.
func (a *app) guardWorkbenchDelete(repoPath, name string, proceed func()) {
	a.guardDeletionIn(repoPath, false, []string{name}, func(ctx context.Context) (repository.BranchHookSession, func(), error) {
		opened, err := repository.Opener{}.Open(ctx, repoPath)
		if err != nil {
			return nil, nil, err
		}
		done := func() {
			if closer, ok := opened.(io.Closer); ok {
				_ = closer.Close()
			}
		}
		session, ok := opened.(repository.BranchHookSession)
		if !ok {
			done()
			return nil, nil, errors.New("this repository cannot be checked")
		}
		return session, done, nil
	}, func([]string) { proceed() })
}

func (a *app) deleteWorkbenchBranch(w *workbenchState, repoPath, name string, force bool) {
	if a.workbench != w {
		return
	}
	git := w.git
	go func() {
		defer a.recoverBackground()
		tip, err := git.DeleteBranch(context.Background(), repoPath, name, force)
		a.update(func() {
			if errors.Is(err, workbench.ErrBranchNotMerged) {
				a.confirmForceDeleteWorkbenchBranch(w, repoPath, name)
				return
			}
			if err != nil {
				a.notify("error", tr("Cannot delete this branch"), workbenchErrorText(err))
			} else {
				a.notify("success", trf("Deleted branch %s", name), trf("It pointed at %s. Run git branch %s %s to bring it back.", shortHash(tip), name, shortHash(tip)))
			}
			if a.workbench == w {
				a.refreshWorkbenchRepo(w, repoPath)
			}
		})
	}()
}

func (a *app) confirmForceDeleteWorkbenchBranch(w *workbenchState, repoPath, name string) {
	a.askConfirm(confirmRequest{
		title:        "Force Delete Branch",
		message:      trf("Force delete branch %s?", name),
		detail:       "Commits that are not merged into HEAD or its upstream are discarded with the branch.",
		confirmLabel: "Force delete",
		destructive:  true,
		run:          func() { a.deleteWorkbenchBranch(w, repoPath, name, true) },
	})
}

// confirmRemoveWorkbenchWorktree asks, then removes a linked worktree. Git
// refuses one with changes, which then asks again before forcing.
func (a *app) confirmRemoveWorkbenchWorktree(w *workbenchState, repoPath, path, name string, force bool) {
	title, detail, label := "Remove Worktree", trf("Git will remove the checkout at %s. Uncommitted changes prevent removal.", path), "Remove"
	if force {
		title, label = "Force Remove Worktree", "Force remove"
		detail = trf("Force removal deletes the checkout at %s even when it has uncommitted changes. This cannot be undone.", path)
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      trf("Remove worktree %s?", name),
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run:          func() { a.removeWorkbenchWorktree(w, repoPath, path, name, force) },
	})
}

func (a *app) removeWorkbenchWorktree(w *workbenchState, repoPath, path, name string, force bool) {
	if a.workbench != w {
		return
	}
	git := w.git
	go func() {
		defer a.recoverBackground()
		err := git.RemoveWorktree(context.Background(), repoPath, path, force)
		a.update(func() {
			switch {
			case err != nil && !force && strings.Contains(err.Error(), "--force"):
				a.confirmRemoveWorkbenchWorktree(w, repoPath, path, name, true)
				return
			case err != nil:
				a.notify("error", tr("Cannot remove this worktree"), workbenchErrorText(err))
			default:
				a.notify("success", trf("Removed worktree %s", name), "")
			}
			if a.workbench == w {
				a.refreshWorkbenchRepo(w, repoPath)
			}
		})
	}()
}

func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}
