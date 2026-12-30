package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// publishState is the dialog that creates a repository on a hosting service for
// the open one, adds it as a remote and pushes the branch.
type publishState struct {
	open              bool
	source            string
	owner             string
	owners            []forge.RepositoryOwner
	name, description string
	visibility        forge.Visibility
	// loading reads the owners, busy creates the repository.
	loading, busy bool
	err           string
	serial        uint64
	cancel        context.CancelFunc
}

var visibilityLabels = map[forge.Visibility]string{
	forge.VisibilityPrivate:  "Private",
	forge.VisibilityInternal: "Internal: anyone signed in to the server",
	forge.VisibilityPublic:   "Public: anyone can see it",
}

func publishVisibilities(account hostingAccount) []forge.Visibility {
	if gitlabInternal(account) {
		return []forge.Visibility{forge.VisibilityPrivate, forge.VisibilityInternal, forge.VisibilityPublic}
	}
	return []forge.Visibility{forge.VisibilityPrivate, forge.VisibilityPublic}
}

// suggestedRepositoryName is a folder's name in the letters every service takes.
func suggestedRepositoryName(folder string) string {
	name := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, folder)
	return strings.Trim(name, "-.")
}

func (a *app) canPublishRepository() bool {
	return a.session != nil && a.canMutateGitWorkspace()
}

func (a *app) openPublishRepository() {
	state := &a.publish
	if !a.canPublishRepository() || state.open || a.actionBusy {
		return
	}
	serial := state.serial
	*state = publishState{open: true, serial: serial, source: a.hostingSource(state.source).key,
		name: suggestedRepositoryName(repoName(a.snapshot.Root)), visibility: forge.VisibilityPrivate}
	a.loadPublishOwners()
}

// closePublishRepository keeps the dialog while the repository is created: the
// server may have it already, and its address must not be lost.
func (a *app) closePublishRepository() {
	if a.publish.busy {
		return
	}
	a.publish.stop()
	a.publish.open = false
}

func (p *publishState) stop() {
	p.serial++
	p.loading = false
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (a *app) loadPublishOwners() {
	state := &a.publish
	state.stop()
	state.owners, state.owner, state.err, state.loading = nil, "", "", true
	source := a.hostingSource(state.source)
	if !slices.Contains(publishVisibilities(source.account), state.visibility) {
		state.visibility = forge.VisibilityPrivate
	}
	serial := state.serial
	ctx, cancel := context.WithTimeout(context.Background(), hostingReadLimit)
	state.cancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		owners, err := a.repositoriesOf(source).Owners(ctx)
		a.updateChanged(func() bool {
			state := &a.publish
			if serial != state.serial {
				return false
			}
			state.loading, state.cancel = false, nil
			if err != nil && len(owners) == 0 {
				state.err = safeError(err)
				return true
			}
			if err != nil {
				a.notify("warning", "Your organizations could not be read", safeError(err))
			}
			state.owners = owners
			if len(owners) > 0 {
				state.owner = owners[0].Name
			}
			return true
		})
	}()
}

func (p *publishState) incomplete() bool {
	return p.busy || p.loading || p.owner == "" || strings.TrimSpace(p.name) == ""
}

// beginPublishRepository creates the repository. It is never retried by itself:
// after a lost answer the server may have it.
func (a *app) beginPublishRepository() {
	state := &a.publish
	if !state.open || state.incomplete() || a.actionBusy {
		return
	}
	at := slices.IndexFunc(state.owners, func(o forge.RepositoryOwner) bool { return o.Name == state.owner })
	if at < 0 {
		return
	}
	request := forge.NewRepository{Owner: state.owners[at], Name: state.name, Description: state.description, Visibility: state.visibility}
	state.stop()
	state.busy, state.err = true, ""
	serial, generation := state.serial, a.generation
	source := a.hostingSource(state.source)
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), hostingReadLimit)
		defer cancel()
		created, err := a.repositoriesOf(source).Create(ctx, request)
		a.updateChanged(func() bool {
			state := &a.publish
			if serial != state.serial {
				return false
			}
			state.busy = false
			if err != nil {
				state.err = safeError(err)
				return true
			}
			a.rememberHostingSource(state.source)
			state.open = false
			a.notify("success", "Created the repository", created.FullName)
			if generation == a.generation {
				a.connectPublished(a.hostedAddress(created))
			}
			return true
		})
	}()
}

// publishedRemoteName is origin, or the first free name after it.
func (a *app) publishedRemoteName() string {
	taken := func(name string) bool {
		return slices.ContainsFunc(a.snapshot.Remotes, func(r repository.Remote) bool { return r.Name == name })
	}
	name := "origin"
	for i := 2; taken(name); i++ {
		name = "origin-" + strconv.Itoa(i)
	}
	return name
}

// connectPublished adds the new repository as a remote and pushes the branch to
// it. The branch is pushed only where this is the one remote: with others there
// it may belong to one of them.
func (a *app) connectPublished(address string) {
	name, push := a.publishedRemoteName(), len(a.snapshot.Remotes) == 0 && a.hasBranchToPush()
	// The form has the address, so that a failure leaves it to try again.
	fill := func(open bool) {
		a.openAddRemote()
		a.remoteName, a.remoteURL, a.showRemoteForm = name, address, open
	}
	if a.actionBusy {
		fill(true)
		return
	}
	fill(false)
	a.beginRepositoryActionMessage(trf("Added remote %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			err := requireBranchRemoteSession(session).AddRemote(ctx, name, address)
			if err != nil {
				a.updateChanged(func() bool { fill(true); return true })
			}
			return err
		}, func() {
			a.remoteName, a.remoteURL = "", ""
			a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, name)
			a.remoteManager.selected = name
			a.syncRemoteRow()
			if push {
				// Through the push hooks, like every push.
				a.pushBranches(nil)
			}
		})
}

// hasBranchToPush says a branch is checked out and has a commit. The list of
// branches is no help: a repository just opened is still reading it.
func (a *app) hasBranchToPush() bool {
	return a.snapshot.Branch != "" && a.snapshot.Head == "" && a.snapshot.HeadHash != "" && !a.snapshot.Unborn
}

func (a *app) publishRepositoryModal() {
	state := &a.publish
	const title = "Create a repository online"
	a.hostingDialog(func() bool { return state.open }, 560, func() string { return title }, a.closePublishRepository, func() {
		busy := func() bool { return state.busy }
		submit := handler(a.beginPublishRepository)
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(pushIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(tr("Creates it on your hosting service and adds it here as a remote.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			iconButton("Close "+title, "Escape", closeIcon, busy, a.closePublishRepository)
		})
		ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8)).Children(func() {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Field(tr("Account"), func() {
							a.hostingSourceSelect(func() string { return state.source }, func(key string) {
								if key != state.source && !state.busy {
									state.source = key
									a.loadPublishOwners()
								}
							})
						})
					})
					ui.Field(tr("Address type"), a.cloneProtocolSelect)
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8)).Children(func() {
					ui.Field(tr("Owner"), func() {
						ui.DynamicOn(live(func() string {
							names := make([]string, len(state.owners))
							for i, owner := range state.owners {
								names[i] = owner.Name
							}
							return strings.Join(names, "\n")
						}), func(names string) {
							recordedInput(selectField(bind(&state.owner), strings.Split(names, "\n"))).Label(tr("Owner")).
								Disabled(liveBool(func() bool { return len(state.owners) == 0 || state.busy })).Style(s.Width(200))
						})
					})
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Field(tr("Repository name")+" *", func() {
							input := textInput(bind(&state.name))
							input.OnSubmit(safeEvent0(submit))
							recordedField(input.Element).Label(tr("Repository name")).AutoFocus().Style(s.Width(s.Fill))
						})
					})
				})
				ui.Field(tr("Description (optional)"), func() {
					input := textInput(bind(&state.description))
					input.OnSubmit(safeEvent0(submit))
					recordedField(input.Element).Label(tr("Description (optional)")).Style(s.Width(s.Fill))
				})
				ui.Field(tr("Visibility"), func() {
					ui.DynamicOn(live(func() string { return state.source }), func(string) {
						choices := publishVisibilities(ui.Untrack(func() hostingSource { return a.hostingSource(state.source) }).account)
						labels := make([]string, len(choices))
						for i, choice := range choices {
							labels[i] = tr(visibilityLabels[choice])
						}
						chosen := bindFunc(func() string { return tr(visibilityLabels[state.visibility]) }, func(label string) {
							if i := slices.Index(labels, label); i >= 0 {
								state.visibility = choices[i]
							}
						})
						recordedInput(selectField(chosen, labels)).Label(tr("Visibility")).Style(s.Width(s.Fill))
					})
				})
				ui.DynamicOn(live(func() string { return state.err }), func(problem string) {
					if problem == "" {
						return
					}
					retry := a.beginPublishRepository
					if len(ui.Untrack(func() []forge.RepositoryOwner { return state.owners })) == 0 {
						retry = a.loadPublishOwners
					}
					a.hostingProblem(problem, retry)
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Show(live(func() bool { return state.busy || state.loading }), func() {
				ui.Spinner().Label(tr("Working"))
				ui.Text(live(func() string {
					if state.busy {
						return tr("Creating the repository…")
					}
					return tr("Reading the account…")
				})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(busy)).OnClick(handler(a.closePublishRepository))
			label := "Create"
			if ui.Untrack(func() bool { return len(a.snapshot.Remotes) == 0 && a.hasBranchToPush() }) {
				label = "Create and push"
			}
			navPrimaryButton(tr(label)).Disabled(liveBool(state.incomplete)).OnClick(safeEvent0(submit))
		})
	})
}
