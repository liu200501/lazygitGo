package app

import (
	"context"
	"errors"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type packageUpdateState struct {
	open, checking, installing, installed bool
	applying                              bool
	release                               *packageRelease
	err                                   string
	// askAgain says the install stopped at the password, which can be retried.
	askAgain bool
	install  func(context.Context, packageRelease, func()) error
	restart  func()
}

func (p *packageUpdateState) canInstall() bool {
	return p.install != nil && p.release != nil && trustedDebianAsset(*p.release)
}

func (s *shell) startPackageInstall() {
	p := &s.packageUpdate
	if p.checking || p.installing || p.installed || !p.canInstall() {
		return
	}
	p.installing = true
	p.applying = false
	p.err, p.askAgain = "", false
	release, install := *p.release, p.install
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportBackgroundPanic(recovered)
				if s.update != nil {
					func() {
						defer func() { _ = recover() }()
						s.update(func() {
							p.installing = false
							p.applying = false
							p.err = describeFault(recovered)
						})
					}()
				}
			}
		}()
		err := install(context.Background(), release, func() {
			s.update(func() { p.applying = true })
		})
		s.update(func() {
			p.installing = false
			p.applying = false
			p.err, p.askAgain = safeError(err), authorizationRefused(err)
			switch {
			case errors.Is(err, errAuthorizationRefused):
				p.err = tr("The password was not accepted, so the update was not installed.")
			case errors.Is(err, errAuthorizationCanceled):
				p.err = tr("The password request was closed, so the update was not installed.")
			}
			if err == nil {
				p.installed = true
				s.availableUpdate = ""
			}
		})
	}()
}

// packageUpdateView is the Debian package's update dialog.
func (s *shell) packageUpdateView() {
	p := &s.packageUpdate
	type step struct {
		open, checking, installing, applying, installed bool
		release                                         string
		err                                             string
	}
	ui.DynamicOn(func() step {
		trackUI()
		key := step{p.open, p.checking, p.installing, p.applying, p.installed, "", p.err}
		if p.release != nil {
			key.release = p.release.Version + " " + p.release.Page
		}
		return key
	}, func(key step) {
		if key.open {
			ui.Overlay(s.packageUpdateDialog)
		}
	})
}

func (s *shell) packageUpdateDialog() {
	p := &s.packageUpdate
	services := currentServices()
	closeDialog := handler(func() {
		p.open = false
		if !p.installing {
			discardDebianDownload()
		}
	})
	muted := st.TextColor(st.Palette.TextMuted)
	back := modalBackdrop()
	modalEnter(back)
	if !p.installing {
		back.OverlayShortcut(0, ui.KeyEscape, closeDialog)
	}
	back.Children(func() {
		ui.Column().Role(ui.RoleDialog).Label(tr("Software update")).
			Style(st.Width(460), st.MaxWidth(st.Percent(92)), st.Padding(18), st.Gap(12),
				st.Background(st.Palette.Background), st.BorderWidth(1), st.BorderColor(st.Palette.Border),
				themed(func(t *ui.Theme) st.Attr { return st.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			ui.Row().Style(st.Gap(10), st.Align(st.Center)).Children(func() {
				ui.Icon(updateIcon).Style(st.FontSize(20), st.TextColor(st.Palette.Accent))
				ui.Text(tr("Software update")).Style(st.FontSize(19), st.FontWeight(st.Bold), st.Grow(1))
				iconButton("Close", "Escape", closeIcon, func() bool { return p.installing }, func() { closeDialog() })
			})
			switch {
			case p.checking:
				packageUpdateStatus(tr("Checking for updates…"))
			case p.installing && p.applying:
				packageUpdateStatus(tr("Installing update…"))
			case p.installing:
				packageUpdateStatus(tr("Downloading update…"))
			case p.installed:
				ui.Text(trf("Version %s is installed. Restart to use it.", p.release.Version))
			case p.release != nil && p.canInstall():
				ui.Text(trf("Version %s is available", p.release.Version))
				ui.Text(tr("Your system will ask for permission to install the update.")).Style(muted)
			case p.release != nil:
				ui.Text(packageUpdateAdvice(*p.release))
			case p.err == "":
				ui.Text(trf("Version %s is the latest release.", currentAppVersion()))
			}
			if p.err != "" {
				ui.ScrollView().Style(st.MaxHeight(140), st.Width(st.Fill)).Children(func() {
					ui.Text(p.err).Style(st.TextColor(st.Palette.Danger)).Selectable()
				})
			}
			ui.Row().Style(st.Gap(8), st.Justify(st.End)).Children(func() {
				dialogSecondaryButton(tr("Close")).Disabled(p.installing).OnClick(safeEvent0(closeDialog))
				if p.release != nil && p.err != "" && !p.askAgain && !p.installing {
					page := projectRepositoryURL + "/releases"
					externalLinkButton(dialogSecondaryButton, tr("Open GitHub releases"), page).OnClick(handler(func() { services.OpenURL(page) }))
				}
				switch {
				case p.installed:
					navPrimaryButton(tr("Restart")).Label(tr("Restart now")).OnClick(handler(p.restart))
				case p.checking || p.installing:
				case p.canInstall() && p.askAgain:
					navPrimaryButton(tr("Enter password again")).OnClick(handler(s.startPackageInstall))
				case p.canInstall():
					navPrimaryButton(tr("Install")).Label(tr("Download and install")).OnClick(handler(s.startPackageInstall))
				case p.release != nil:
					page := p.release.Page
					if page == "" {
						page = projectRepositoryURL + "/releases"
					}
					externalLinkButton(navPrimaryButton, tr("Release notes and downloads"), page).OnClick(handler(func() { services.OpenURL(page) }))
				case p.err != "":
					navPrimaryButton(tr("Retry")).Label(tr("Try again")).OnClick(handler(s.checkForUpdates))
				}
			})
		})
	})
}

func packageUpdateStatus(text string) {
	ui.Row().Style(st.Gap(8), st.Align(st.Center)).Children(func() {
		ui.Spinner().Label(text)
		ui.Text(text)
	})
}
