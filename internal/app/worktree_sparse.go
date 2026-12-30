package app

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// worktreeSparseState is the dialog that changes a worktree's sparse folders.
type worktreeSparseState struct {
	open    bool
	path    string
	name    string
	text    string
	loaded  []string
	loading bool
	err     string
	token   uint64
}

// openWorktreeSparseForm shows the worktree's folders, read from Git.
func (a *app) openWorktreeSparseForm(worktree repository.Worktree) {
	if a.actionBusy || a.session == nil || worktree.Missing {
		return
	}
	token := a.worktreeSparse.token + 1
	a.worktreeSparse = worktreeSparseState{open: true, path: worktree.Path, name: worktree.Name, loading: true, token: token}
	session, ctx, generation := a.session, a.repositoryWork.Context(), a.generation
	go func() {
		defer a.recoverBackground()
		paths, err := requireWorktreeSession(session).SparseCheckoutPaths(ctx, worktree.Path)
		a.update(func() {
			state := &a.worktreeSparse
			if token != state.token || generation != a.generation {
				return
			}
			state.loading = false
			if err != nil {
				state.err = safeError(err)
				return
			}
			state.loaded, state.text = paths, strings.Join(paths, "\n")
		})
	}()
}

// sparseChanged reports whether there is something to save. Until the folders
// are read there is not: saving an empty field would check everything out.
func (a *app) sparseChanged() bool {
	state := &a.worktreeSparse
	return !state.loading && state.err == "" && !slices.Equal(splitWorktreePaths(state.text), state.loaded)
}

func (a *app) saveWorktreeSparse() {
	if a.actionBusy || !a.sparseChanged() {
		return
	}
	path, paths := a.worktreeSparse.path, splitWorktreePaths(a.worktreeSparse.text)
	a.beginRepositoryActionMessage(trf("Updated the folders of %s", a.worktreeSparse.name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).SetSparseCheckout(ctx, path, paths)
		}, func() { a.worktreeSparse.open = false })
}

func (a *app) worktreeSparseModal() {
	a.repositoryFormModal(&a.worktreeSparse.open, 600, "Sparse Checkout Folders",
		"Choose which folders this worktree has on disk. Your commits and history are not changed.", worktreesIcon, func() {
			state := &a.worktreeSparse
			muted := s.TextColor(s.Palette.TextMuted)
			ui.Text(live(func() string { return state.path })).Style(muted, smallText(1), s.SingleLine(true))
			ui.DynamicOn(live(func() string {
				switch {
				case state.loading:
					return tr("Reading the folders…")
				case state.err != "":
					return state.err
				case len(state.loaded) == 0:
					return tr("This worktree has every file. List folders to keep only those.")
				}
				return tr("One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.")
			}), func(note string) { ui.Text(note).Style(muted) })
			textArea(bind(&state.text)).Placeholder(tr("One folder per line, for example:\nsrc/server\ndocs/api")).
				Lines(6, 12).Label(tr("Sparse checkout folders")).
				Disabled(liveBool(func() bool { return state.loading || state.err != "" }))
			a.worktreeFormButtons(&state.open, "Save",
				func() bool { return a.actionBusy || !a.sparseChanged() }, a.saveWorktreeSparse)
		})
}
