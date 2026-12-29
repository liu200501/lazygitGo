package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// jjRepositoryMenu is behind the header's jj badge: the repository's
// workspaces and what concerns the working copy as a whole.
func (a *app) jjRepositoryMenu(m *ui.Menu) {
	for _, workspace := range a.snapshot.JJWorkspaces {
		label := workspace.Name
		if workspace.Current {
			label = trf("%s (this one)", workspace.Name)
		}
		m.Submenu(label, func(sub *ui.Menu) {
			sub.Item(tr("Open in new tab")).Disabled(workspace.Current || workspace.Path == "").OnClick(handler(func() {
				a.openWorktree(repository.Worktree{Path: workspace.Path})
			}))
			sub.Item(tr("Forget workspace")).Disabled(a.actionBusy || workspace.Current).OnClick(handler(func() {
				a.offerJJAction("Forget workspace", workspace.Name+" · "+workspace.Path,
					repository.JJAction{Kind: repository.JJWorkspaceForget, Name: workspace.Name})
			}))
			sub.Item(tr("Rename workspace")).Disabled(a.actionBusy || !workspace.Current).OnClick(handler(func() {
				a.offerJJAction("Rename workspace", workspace.Name,
					repository.JJAction{Kind: repository.JJWorkspaceRename, NewName: workspace.Name})
			}))
			sub.Item(tr("Delete workspace and its folder")).Disabled(a.actionBusy || workspace.Current || workspace.Path == "").OnClick(handler(func() {
				a.offerJJAction("Delete workspace and its folder", workspace.Name+" · "+workspace.Path,
					repository.JJAction{Kind: repository.JJWorkspaceRemove, Name: workspace.Name})
			}))
		})
	}
	m.Item(tr("Add workspace")).Disabled(a.actionBusy).OnClick(handler(a.offerJJWorkspaceAdd))
	if a.snapshot.JJStale {
		m.Item(tr("Update stale working copy")).Disabled(a.actionBusy).OnClick(handler(a.offerJJUpdateStale))
	}
	m.Separator()
	m.Item(tr("Go to the parent change")).Disabled(a.actionBusy || a.snapshot.JJStale).OnClick(handler(func() {
		a.offerJJAction("Go to the parent change", "@ "+shortJJHead(a.snapshot), repository.JJAction{Kind: repository.JJPrev})
	}))
	m.Item(tr("Go to the child change")).Disabled(a.actionBusy || a.snapshot.JJStale).OnClick(handler(func() {
		a.offerJJAction("Go to the child change", "@ "+shortJJHead(a.snapshot), repository.JJAction{Kind: repository.JJNext})
	}))
	a.jjPushManyMenu(m)
	m.Separator()
	m.Item(tr("Sparse paths")).Disabled(a.actionBusy || a.snapshot.JJStale).OnClick(handler(a.offerJJSparse))
	m.Item(tr("Set author")).Disabled(a.actionBusy).OnClick(handler(a.offerJJIdentity))
	m.Item(tr("jj diagnostics")).OnClick(handler(a.showJJDiagnostics))
	if session, ok := a.session.(interface{ JJColocated() bool }); ok && session.JJColocated() {
		m.Separator()
		m.Item(tr("Open with Git")).Disabled(a.actionBusy).OnClick(handler(a.offerGitOpen))
	}
}

// offerGitOpen says what mixing the two costs before a colocated repository
// reopens with Git.
func (a *app) offerGitOpen() {
	detail := tr("jj leaves HEAD detached, so check out a branch before committing. A commit that Git rewrites can show up in jj as a divergent change.")
	if a.jjHasConflicts() {
		detail += "\n\n" + tr("This repository has jj conflicts. Git cannot read them, so those commits will look wrong until you resolve them in jj.")
	}
	a.askConfirm(confirmRequest{
		title: "Open with Git", message: a.snapshot.Root, detail: detail,
		confirmLabel: "Open",
		run:          func() { a.openRepositoryWith(true) },
	})
}

func (a *app) jjHasConflicts() bool {
	return slices.ContainsFunc(a.snapshot.Files, func(f repository.File) bool { return f.JJConflict }) ||
		slices.ContainsFunc(a.snapshot.Commits, func(c repository.Commit) bool { return c.Conflict })
}

// openRepositoryWith remembers which of Git and jj reads this colocated
// repository, and reopens it.
func (a *app) openRepositoryWith(git bool) {
	root := a.snapshot.Root
	if root == "" || a.actionBusy {
		return
	}
	chosen := slices.DeleteFunc(slices.Clone(a.settings.JJGitRepositories), func(path string) bool { return path == root })
	if git {
		chosen = append(chosen, root)
	}
	a.settings.JJGitRepositories = chosen
	a.saveSettings()
	repository.SetJJGitRepositories(chosen)
	a.beginOpenWithPolicy(openAllowPlainEditor)
}

func (a *app) offerJJWorkspaceAdd() {
	a.offerJJAction("Add workspace", a.snapshot.Root, repository.JJAction{Kind: repository.JJWorkspaceAdd})
}

func (a *app) offerJJUpdateStale() {
	a.offerJJAction("Update stale working copy", a.snapshot.Root, repository.JJAction{Kind: repository.JJUpdateStale})
}

func jjWorkspaceFields(action *repository.JJAction) func() {
	return func() {
		ui.Field(tr("Workspace name"), func() {
			recordedField(textInput(bind(&action.Name)).Element).Label(tr("Workspace name")).Style(s.Width(s.Fill))
		})
		ui.Field(tr("Directory"), func() {
			input := textInput(bind(&action.Path)).Placeholder(tr("Leave empty to place it beside this repository, named after both"))
			recordedField(input.Element).Label(tr("Directory")).Style(s.Width(s.Fill))
		})
	}
}

// offerJJSparse edits the paths the working copy keeps, one a line.
func (a *app) offerJJSparse() {
	a.readJJ(func(ctx context.Context, reader repository.JJSetupSession) (func(), error) {
		paths, err := reader.JJSparsePatterns(ctx)
		if err != nil {
			return nil, err
		}
		view := a.snapshot
		return func() {
			text := strings.Join(paths, "\n")
			a.askConfirm(confirmRequest{
				title: "Sparse paths", message: view.Root, confirmLabel: "Apply",
				detail: "One path on each line. A dot keeps everything. Files outside these paths leave the working copy but stay in history.",
				input:  &text, inputLabel: "Paths",
				run: func() {
					var keep []string
					for line := range strings.SplitSeq(text, "\n") {
						if line = strings.TrimSpace(line); line != "" {
							keep = append(keep, line)
						}
					}
					a.beginRepositoryActionMessage(tr("Sparse paths"), "", func(ctx context.Context, session repository.Session) error {
						writer, ok := session.(repository.JJActionSession)
						if !ok {
							return repository.ErrJJReadOnly
						}
						return writer.ApplyJJAction(view.ReadContext(ctx), repository.JJAction{Kind: repository.JJSparseSet, Paths: keep})
					}, a.showJJWarnings)
				},
			})
		}, nil
	})
}

// offerJJIdentity sets the author jj commits with. jj keeps its own, apart
// from Git's, so without it every commit reads "(no email set)". The fields
// start from jj's values, else from Git's.
func (a *app) offerJJIdentity() {
	a.readJJ(func(ctx context.Context, reader repository.JJSetupSession) (func(), error) {
		name, email, err := reader.JJIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if git, ok := a.session.(interface {
			UserIdentity(context.Context) (string, string, error)
		}); ok && (name == "" || email == "") {
			if gitName, gitEmail, err := git.UserIdentity(ctx); err == nil {
				name, email = cmp.Or(name, gitName), cmp.Or(email, gitEmail)
			}
		}
		root := a.snapshot.Root
		return func() {
			a.askConfirm(confirmRequest{
				title: "Set author", message: root, confirmLabel: "Save",
				detail: "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.",
				fields: func() {
					ui.Field(tr("Name"), func() {
						recordedField(textInput(bind(&name)).Element).Label(tr("Name")).Style(s.Width(s.Fill))
					})
					ui.Field(tr("Email"), func() {
						recordedField(textInput(bind(&email)).Element).Label(tr("Email")).Style(s.Width(s.Fill))
					})
				},
				run: func() {
					a.beginRepositoryActionMessage(tr("Set author"), "", func(ctx context.Context, session repository.Session) error {
						setup, ok := session.(repository.JJSetupSession)
						if !ok {
							return repository.ErrJJReadOnly
						}
						return setup.SetJJIdentity(ctx, name, email)
					}, nil)
				},
			})
		}, nil
	})
}

func (a *app) showJJDiagnostics() {
	a.readJJ(func(ctx context.Context, reader repository.JJSetupSession) (func(), error) {
		lines, err := reader.JJDiagnostics(ctx)
		if err != nil {
			return nil, err
		}
		root := a.snapshot.Root
		return func() {
			a.askConfirm(confirmRequest{
				title: "jj diagnostics", message: root, confirmLabel: "Close", informational: true,
				notice: func() confirmNotice { return confirmNotice{title: tr("Version and settings"), items: lines} },
				run:    func() {},
			})
		}, nil
	})
}

// readJJ reads off the window's thread and then shows what it read, unless the
// repository changed meanwhile.
func (a *app) readJJ(read func(context.Context, repository.JJSetupSession) (func(), error)) {
	reader, ok := a.session.(repository.JJSetupSession)
	if !ok || a.confirm != nil {
		return
	}
	generation := a.generation
	parent := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, 30*time.Second)
		defer cancel()
		show, err := read(ctx, reader)
		a.update(func() {
			if a.generation != generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			if a.confirm == nil {
				show()
			}
		})
	}()
}

// initJJ sets jj up beside the open Git repository, then opens it again so
// that jj reads it.
func (a *app) initJJ() {
	if a.actionBusy || a.session == nil || a.jjMode() {
		return
	}
	a.askConfirm(confirmRequest{
		title: "Set up jj here", message: a.snapshot.Root, confirmLabel: "Set up",
		detail: "Runs jj git init --colocate. Git keeps working, and history is then changed with jj.",
		run: func() {
			a.beginRepositoryActionMessage(tr("Set up jj here"), "", func(ctx context.Context, session repository.Session) error {
				setup, ok := session.(repository.JJSetupSession)
				if !ok {
					return repository.ErrJJReadOnly
				}
				return setup.InitJJ(ctx)
			}, a.beginOpen)
		},
	})
}
