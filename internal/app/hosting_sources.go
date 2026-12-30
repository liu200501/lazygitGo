package app

import (
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hostingSource is an account the app can list or create repositories with: a
// saved Git hosting configuration, or gh's and glab's own sign-in.
type hostingSource struct {
	key     string
	account hostingAccount
}

func (h hostingSource) label() string {
	if h.account.Name != "" {
		return h.account.Name
	}
	return defaultHostingProfileName(h.account)
}

// newHostingRepositories is a seam for tests, which must not start gh or glab.
var newHostingRepositories = func(provider string, env []string) hostingRepositories {
	return forge.NewRepositoryHost(repository.NewHostingAccountRunner(repository.PullRequestProvider(provider), env))
}

// hostingSources are the saved configurations first, then the public sites
// none of them is for, which gh and glab may be signed in to.
func (a *app) hostingSources() []hostingSource {
	var sources []hostingSource
	covered := map[string]bool{}
	for _, account := range a.settings.HostingAccounts {
		if forge.CanHostRepositories(forge.Provider(account.Provider)) {
			sources = append(sources, hostingSource{key: account.ID, account: account})
			covered[hostingHostname(account.URL)] = true
		}
	}
	for _, account := range []hostingAccount{
		{Provider: hostingProviderGitHub, URL: "https://github.com"},
		{Provider: hostingProviderGitLab, URL: "https://gitlab.com"},
	} {
		if !covered[hostingHostname(account.URL)] {
			sources = append(sources, hostingSource{key: "cli/" + account.Provider, account: account})
		}
	}
	return sources
}

// hostingSource is the source of the given key, else the one used last, else
// the first.
func (a *app) hostingSource(key string) hostingSource {
	sources := a.hostingSources()
	for _, wanted := range []string{key, a.settings.HostingSource} {
		if i := slices.IndexFunc(sources, func(h hostingSource) bool { return h.key == wanted }); i >= 0 {
			return sources[i]
		}
	}
	return sources[0]
}

// repositoriesOf opens a source with its saved token, or without one with the
// sign-in of gh or glab. The keychain can keep it waiting, so it is not for the
// UI goroutine.
func (a *app) repositoriesOf(source hostingSource) hostingRepositories {
	token, found, err := a.hostingToken(source.account)
	env := hostingLoginEnvironment(source.account, "")
	if err == nil && found {
		env = hostingEnvironment(source.account, token, "")
	}
	return newHostingRepositories(source.account.Provider, env)
}

// rememberHostingSource keeps the account for the next time.
func (a *app) rememberHostingSource(key string) {
	if a.settings.HostingSource != key {
		a.settings.HostingSource = key
		a.saveSettings()
	}
}

// hostingSourceSelect chooses the account.
func (a *app) hostingSourceSelect(chosen func() string, choose func(string)) {
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	selects := ui.SelectBase(bindFunc(chosen, choose))
	selects.Trigger.Label(tr("Account")).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(7, 10), s.Gap(8), s.Align(s.Center),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded, classicBevel(false))
	face := func(source hostingSource) {
		ui.Icon(hostingProviderIcon(hostingProviderName(source.account.Provider))).Style(s.FontSize(15), s.NoShrink(true))
		ui.Text(source.label()).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	}
	selects.Trigger.Children(func() {
		ui.DynamicOn(live(chosen), func(key string) {
			face(ui.Untrack(func() hostingSource { return a.hostingSource(key) }))
			ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
	recordedInput(selects.Trigger)
	selects.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		for _, source := range ui.Untrack(a.hostingSources) {
			item := selects.Item(source.key).Label(source.label())
			item.Style(s.Padding(7, 10), s.Gap(8), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Focused(s.Background(s.Palette.SurfaceHover)))
			item.Children(func() { face(source) })
		}
	})
}

// cloneProtocols are the kinds of address, HTTPS first.
var cloneProtocols = []string{"HTTPS", "SSH"}

func (a *app) cloneProtocol() string {
	if a.settings.CloneOverSSH {
		return cloneProtocols[1]
	}
	return cloneProtocols[0]
}

// cloneProtocolSelect chooses between HTTPS and SSH addresses, for every
// repository from then on.
func (a *app) cloneProtocolSelect() {
	choice := bindFunc(a.cloneProtocol, func(name string) {
		a.settings.CloneOverSSH = name == cloneProtocols[1]
		a.saveSettings()
	})
	recordedInput(selectField(choice, cloneProtocols)).Label(tr("Address type")).
		Tooltip(tr("HTTPS uses your credential helper, SSH your key")).Style(s.Width(110), s.NoShrink(true))
}

// hostedAddress is the address to clone or push with. A server may offer one
// kind only.
func (a *app) hostedAddress(item forge.HostedRepository) string {
	first, second := item.HTTPS, item.SSH
	if a.settings.CloneOverSSH {
		first, second = second, first
	}
	if first == "" {
		return second
	}
	return first
}

// hostingProblem shows why an account could not be read, with the two ways out.
func (a *app) hostingProblem(problem string, retry func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Danger.Alpha(0.1)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.45)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Text(problem).Style(smallText(1)).Selectable()
		ui.Row().Style(s.Gap(8)).Children(func() {
			navButton(tr("Try again")).OnClick(handler(retry))
			navButton(tr("Git setup")).OnClick(handler(a.openHostingAccess))
		})
	})
}

// gitlabInternal says the account's server has GitLab's third visibility.
// GitLab.com no longer takes it.
func gitlabInternal(account hostingAccount) bool {
	parsed, err := url.Parse(account.URL)
	return account.Provider == hostingProviderGitLab && err == nil && !strings.EqualFold(parsed.Hostname(), "gitlab.com")
}
