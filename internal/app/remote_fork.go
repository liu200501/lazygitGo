package app

import (
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"net/url"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// forkRemoteURL is base with the account that owns the repository replaced by
// owner (a group path becomes owner/repo): the address of that account's fork. It reads the usual shapes (an
// https or ssh URL, and the scp-like git@host:owner/repo) and reports false for
// one that has no owner to replace, such as a local path.
func forkRemoteURL(base, owner string) (string, bool) {
	base, owner = strings.TrimSpace(base), strings.Trim(strings.TrimSpace(owner), "/")
	if base == "" || owner == "" || strings.ContainsAny(owner, " \t:@\\") {
		return "", false
	}
	if strings.Contains(base, "://") {
		u, err := url.Parse(base)
		if err != nil || u.Host == "" {
			return "", false
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return "", false
		}
		u.Path = "/" + owner + "/" + parts[len(parts)-1]
		return u.String(), true
	}
	colon := strings.Index(base, ":")
	if colon <= 0 || strings.Contains(base[:colon], "/") {
		return "", false
	}
	parts := strings.Split(strings.Trim(base[colon+1:], "/"), "/")
	if len(parts) < 2 {
		return "", false
	}
	return base[:colon+1] + owner + "/" + parts[len(parts)-1], true
}

func (a *app) beginAddForkRemote() {
	owner := strings.TrimSpace(a.forkRemoteOwner)
	forkURL, ok := forkRemoteURL(a.forkRemoteBase, owner)
	if !ok || a.actionBusy || a.session == nil {
		return
	}
	a.beginRepositoryActionMessage(trf("Added remote %s", owner), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).AddRemote(ctx, owner, forkURL)
		}, func() {
			a.fetchRemotes()
			a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, owner)
			a.syncRemoteRow()
			a.showForkRemote = false
		})
}

func (a *app) forkRemoteModal() {
	a.repositoryFormModal(&a.showForkRemote, 520, "Add Fork Remote",
		"Name the account that owns the fork. The remote takes its name and this repository's address.",
		remotesIcon, func() {
			owner := textInput(bind(&a.forkRemoteOwner)).Placeholder(tr("octocat"))
			recordedField(owner.Element).Label(tr("Fork owner")).AutoFocus()
			preview := func() (string, bool) { return forkRemoteURL(a.forkRemoteBase, a.forkRemoteOwner) }
			ui.DynamicOn(live(func() string {
				address, ok := preview()
				if !ok {
					return ""
				}
				return address
			}), func(address string) {
				if address != "" {
					ui.Text(address).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).Tooltip(address)
				}
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
					OnClick(handler(func() { a.showForkRemote = false }))
				navPrimaryButton(tr("Add")).Label(tr("Add fork remote")).Disabled(liveBool(func() bool {
					_, ok := preview()
					return a.actionBusy || !ok
				})).OnClick(handler(a.beginAddForkRemote))
			})
		})
}
