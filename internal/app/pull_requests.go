package app

import (
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// withPullRequestSetup performs an explicit, user-initiated auth preflight.
// It never runs while building views, and prevents duplicate checks. The
// original action continues on the UI thread once gh or glab is ready.
func (a *app) withPullRequestSetup(onReady func()) {
	if a.prSetupBusy || a.actionBusy || a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		a.notifyHostingNotApplied()
		return
	}
	a.prSetupBusy = true
	session := a.session
	a.applyHostingHints(session)
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := requireHostingSession(session).CheckPullRequestReady(ctx)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.prSetupBusy = false
			if err != nil {
				a.notifyError(err)
				return
			}
			onReady()
		})
	}()
}

func (a *app) confirmOpenPullRequest() {
	if !a.canSyncCurrentBranch() || a.snapshot.Branch == "" {
		return
	}
	a.withPullRequestSetup(a.confirmOpenPullRequestReady)
}

func (a *app) confirmOpenPullRequestReady() {
	if !a.canSyncCurrentBranch() || a.actionBusy || a.session == nil || a.snapshot.Branch == "" {
		return
	}
	branch := a.snapshot.Branch
	a.confirmAttention("Open Pull Request", a.snapshot.Branch,
		"This opens the branch's existing pull request in a browser using gh or glab, whichever supports your remote.", func() {
			var url string
			a.beginRepositoryActionMessage(tr("Opened the pull request"), "",
				func(ctx context.Context, session repository.Session) error {
					var err error
					url, err = requireHostingSession(session).OpenPullRequest(ctx, branch)
					return err
				}, func() {
					if a.openExternalURL != nil && url != "" {
						a.openExternalURL(url)
					}
				})
		})
}

func (a *app) hostingSettingsButton() {
	button := compactIconButton(navButton("")).Style(s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("Git hosting settings")).Tooltip(tr("Create, edit and load named Git hosting settings"))
	button.Children(func() {
		ui.Icon(gitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Text))
	})
	button.OnClick(handler(a.openHostingAccess))
}
