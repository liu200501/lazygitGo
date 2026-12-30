package app

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// remoteManager is the Manage Remotes dialog: the remotes on the left, the
// chosen one's settings and actions on the right.
type remoteManager struct {
	open     bool
	selected string
	// name and url are what the fields hold until they are saved.
	name, url string
	// query narrows the list by name or URL.
	query string
}

func (a *app) openRemoteManager() {
	a.remoteManager = remoteManager{open: true}
}

// managedRemote is the chosen remote, else the first.
func (a *app) managedRemote() (repository.Remote, bool) {
	remotes := a.snapshot.Remotes
	if len(remotes) == 0 {
		return repository.Remote{}, false
	}
	at := slices.IndexFunc(remotes, func(r repository.Remote) bool { return r.Name == a.remoteManager.selected })
	return remotes[max(at, 0)], true
}

func firstURL(remote repository.Remote) string {
	if len(remote.URLs) == 0 {
		return ""
	}
	return remote.URLs[0]
}

// saveManagedRemote writes the fields of the chosen remote to Git.
func (a *app) saveManagedRemote() {
	remote, ok := a.managedRemote()
	name, url := strings.TrimSpace(a.remoteManager.name), strings.TrimSpace(a.remoteManager.url)
	if !ok || a.actionBusy || a.session == nil || name == "" || url == "" ||
		name == remote.Name && url == firstURL(remote) {
		return
	}
	oldName := remote.Name
	a.confirmAttention("Edit remote", oldName+" → "+name+"\n"+url, "This changes the remote destination used by future fetches, pulls, and pushes.", func() {
		a.beginRepositoryActionMessage(trf("Updated remote %s", name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).UpdateRemote(ctx, oldName, name, url)
			}, func() {
				a.autoFetchStopped = false
				a.fetchRemotes()
				a.moveRemoteWebURLOverride(oldName, name)
				a.remoteManager.selected = name
			})
	})
}

func (a *app) remoteManagerModal() {
	covered := func() bool {
		return a.confirm != nil || a.showRemoteForm || a.showForkRemote || a.showRemoteWebURLForm || a.publish.open
	}
	a.repositoryFormModalUnder(&a.remoteManager.open, covered, 760, "Manage Remotes", "Fetch, edit or remove a remote.", remotesIcon, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(360)).Children(func() {
			ui.DynamicOn(live(func() bool { return len(a.snapshot.Remotes) > 0 }), func(any bool) {
				if !any {
					// Nothing to list: only the way to add the first one.
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(a.remoteManagerAdd)
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					collapsiblePaneSplitNested(&a.remoteListWidth, &a.remoteListCollapsed, "Show the remote list",
						a.remoteManagerList, func() {
							ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Padding(0, 0, 0, 12)).
								Children(a.remoteManagerDetails)
						})
				})
			})
		})
		ui.Show(live(func() bool { return a.fetching != nil }), a.fetchStatusLine)
	}, nil, nil)
}

// remoteManagerAdd opens the Add Remote form, where the repository allows it.
func (a *app) remoteManagerAdd() {
	ui.Show(live(a.canEditRemotes), func() {
		iconTextButton("Add remote", "Add a remote. A repository can have several.", stageIcon, false, a.openAddRemote).
			Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	})
}

// listedRemotes are the remotes the dialog's search leaves in the list.
func (a *app) listedRemotes() []repository.Remote {
	query := strings.ToLower(strings.TrimSpace(a.remoteManager.query))
	var listed []repository.Remote
	for _, remote := range a.snapshot.Remotes {
		// By name, which is what the list shows: nearly every URL has any
		// short word somewhere in it.
		if query == "" || strings.Contains(strings.ToLower(remote.Name), query) {
			listed = append(listed, remote)
		}
	}
	return listed
}

// remoteManagerList is the search, the remotes, which scroll, and Add remote
// under them, in reach however many there are.
func (a *app) remoteManagerList() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8), s.Padding(0, 12, 0, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
			field := searchField(bind(&a.remoteManager.query)).Placeholder(tr("Search remotes"))
			recordedField(field.Element).Label(tr("Search remotes")).Style(s.Grow(1), s.MinWidth(0))
			paneCollapseButton(&a.remoteListCollapsed, "Collapse remote list")
		})
		ui.Show(live(func() bool { return len(a.listedRemotes()) == 0 }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No remotes match")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			a.remoteManagerRows()
		})
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(a.remoteManagerAdd)
	})
}

// remoteManagerRows are the listed remotes, which scroll.
func (a *app) remoteManagerRows() {
	ui.ScrollView().Label(tr("Remotes")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(live(func() string {
			listed := a.listedRemotes()
			names := make([]string, len(listed))
			for i, remote := range listed {
				names[i] = remote.Name
			}
			return strings.Join(names, "\x00")
		}), func(string) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, remote := range ui.Untrack(a.listedRemotes) {
					name := remote.Name
					row := navButtonBase().Key(name).Label(name)
					docsRow(row, func() bool {
						chosen, ok := a.managedRemote()
						return ok && chosen.Name == name
					}).Style(s.Padding(7, 10)).OnClick(handler(func() { a.remoteManager.selected = name }))
					row.Children(func() {
						ui.Icon(remotesIcon).Style(s.FontSize(14), s.NoShrink(true))
						ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0))
					})
				}
			})
		})
	})
}

// remoteManagerDetails is made again for another remote, or when the chosen
// one's saved name or address changes, so the fields start from what Git has.
func (a *app) remoteManagerDetails() {
	type shown struct{ name, url string }
	ui.DynamicOn(live(func() shown {
		remote, _ := a.managedRemote()
		return shown{remote.Name, firstURL(remote)}
	}), func(saved shown) {
		remote, ok := a.managedRemote()
		if !ok {
			return
		}
		a.remoteManager.selected, a.remoteManager.name, a.remoteManager.url = saved.name, saved.name, saved.url
		a.remoteManagerForm(remote, saved.name, saved.url)
	})
}

func (a *app) remoteManagerForm(remote repository.Remote, name, url string) {
	services := currentServices()
	busy := func() bool { return a.actionBusy }
	editable := a.canEditRemotes()
	changed := func() bool { return a.remoteManager.name != name || a.remoteManager.url != url }
	invalid := func() bool {
		return a.actionBusy || !changed() || strings.TrimSpace(a.remoteManager.name) == "" || strings.TrimSpace(a.remoteManager.url) == ""
	}
	caption := func(text string) {
		ui.Text(tr(text)).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
			flatIconButton("Fetch remote", "Fetch remote", fetchIcon, 15, 5,
				func() bool { return a.actionBusy || !a.canFetchAndTag() }, func() { a.beginFetchRemote(remote) })
			if _, ok := forkRemoteURL(url, "owner"); ok && editable {
				flatIconButton("Add fork remote", "Add fork remote", pullRequestIcon, 15, 5, busy, func() {
					a.forkRemoteBase, a.forkRemoteOwner, a.showForkRemote = url, "", true
				})
			}
			if editable {
				flatIconButton("Remove remote", "Remove remote", trashIcon, 15, 5, busy, func() { a.confirmRemoveRemote(remote) }).
					Style(s.TextColor(s.Palette.Danger))
			}
		})
		submit := handler(func() {
			if !invalid() {
				a.saveManagedRemote()
			}
		})
		caption("Remote name")
		nameField := textInput(bind(&a.remoteManager.name))
		nameField.Disabled(!editable)
		nameField.OnSubmit(safeEvent0(submit))
		recordedField(nameField.Element).Label(tr("Remote name"))
		caption("Remote URL")
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			urlField := textInput(bind(&a.remoteManager.url))
			urlField.Disabled(!editable)
			urlField.OnSubmit(safeEvent0(submit))
			recordedField(urlField.Element).Label(tr("Remote URL")).Style(s.Grow(1), s.MinWidth(0))
			flatIconButton("Copy URL", "Copy URL", copyIcon, 14, 5, func() bool { return url == "" },
				func() { a.notifyCopied(services, "remote URL", url) })
		})
		ui.Show(live(changed), func() {
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				dialogSecondaryButton(tr("Restore original")).Disabled(liveBool(busy)).
					Tooltip(tr("Restore the remote name and fetch URL saved in Git.")).
					OnClick(handler(func() { a.remoteManager.name, a.remoteManager.url = name, url }))
				navPrimaryButton(tr("Save")).Label(tr("Save changes")).Disabled(liveBool(invalid)).OnClick(safeEvent0(submit))
			})
		})
		caption("Web page")
		web := func() string { return a.remoteWebAddress(remote) }
		none := func() bool { return web() == "" }
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(live(web)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
			flatIconButton("Open in browser", "Open in browser", externalLinkIcon, 14, 5, none,
				func() { a.openRemoteWebURL(services, remote) })
			flatIconButton("Copy web URL", "Copy web URL", copyIcon, 14, 5, none,
				func() { a.copyRemoteWebURL(services, remote) })
			flatIconButton("Edit web URL", "Edit web URL", editIcon, 14, 5, nil,
				func() { a.openEditRemoteWebURL(remote) })
		})
	})
}
