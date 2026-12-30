package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

var hostingRouteIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="18" r="2.5"/><circle cx="19" cy="6" r="2.5"/><path d="M7.5 18H15a3 3 0 0 0 0-6H9a3 3 0 0 1 0-6h7.5"/></svg>`))

// A repository on another machine can be read at its Git server in three ways:
// with that machine's own gh or glab, or with the access saved here, connecting
// from there or from here. Each repository keeps its own choice.

// hostingRoutes is what chooses and tries one of the ways in a session.
type hostingRoutes interface {
	SetHostingRoute(repository.HostingRoute)
	CheckHostingAccess(context.Context, repository.HostingRoute, repository.PullRequestProvider, []string) (string, error)
}

// hostingRouteCheck is what trying the chosen way has told.
type hostingRouteCheck struct {
	seq     int
	busy    bool
	done    bool
	who     string
	problem string
}

func normalizeHostingRoutes(routes map[string]repository.HostingRoute) map[string]repository.HostingRoute {
	result := map[string]repository.HostingRoute{}
	for path, route := range routes {
		if strings.TrimSpace(path) != "" && route.Valid() && route != repository.HostingRouteUsual {
			result[cleanRecentPath(path)] = route
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// chosenHostingRoute is the way the user chose for the open repository, or the
// usual one. gh and glab are the only tools with a login of their own.
func (a *app) chosenHostingRoute() repository.HostingRoute {
	if a.session == nil {
		return repository.HostingRouteUsual
	}
	if _, elsewhere := a.repositoryMachineKind(); !elsewhere {
		return repository.HostingRouteUsual
	}
	route := a.settings.HostingRoutes[hostingBindingKey(a.remoteWebRepositoryKey())]
	if route == repository.HostingRouteMachine && !hasOwnTool(a.hostedProvider()) {
		return repository.HostingRouteUsual
	}
	return route
}

// repositoryMachineKind is gitMachine without a look at the disk, for drawing.
func (a *app) repositoryMachineKind() (gitMachineKind, bool) {
	if a.location.IsRemote() {
		if _, ok := sshworkspace.ContainerProfileFromID(a.location.ProfileID); ok {
			return machineContainer, true
		}
		return machineServer, true
	}
	_, _, ok := repository.WSLLocation(a.snapshot.Root)
	return machineWSL, ok
}

func hasOwnTool(provider string) bool {
	return provider == hostingProviderGitHub || provider == hostingProviderGitLab
}

// hostingRouteInUse is chosenHostingRoute with what the usual way comes to.
func (a *app) hostingRouteInUse() repository.HostingRoute {
	if route := a.chosenHostingRoute(); route != repository.HostingRouteUsual {
		return route
	}
	if kind, ok := a.repositoryMachineKind(); ok && kind == machineServer && hasOwnTool(a.hostedProvider()) {
		return repository.HostingRouteMachine
	}
	return repository.HostingRouteHere
}

// chooseHostingRoute keeps the way for the open repository and reads it anew.
func (a *app) chooseHostingRoute(route repository.HostingRoute) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if a.session == nil || key == "" || route == repository.HostingRouteMachine && !hasOwnTool(a.hostedProvider()) {
		return
	}
	a.gitReady.there.route = hostingRouteCheck{seq: a.gitReady.there.route.seq + 1}
	if a.settings.HostingRoutes[key] == route {
		return
	}
	// Other windows may be reading the map.
	routes := maps.Clone(a.settings.HostingRoutes)
	if routes == nil {
		routes = map[string]repository.HostingRoute{}
	}
	routes[key] = route
	a.settings.HostingRoutes = routes
	a.saveSettings()
	a.applyHostingAccess(a.session)
	a.notifyHostingAccessChanged()
	if a.changeRequests.loaded || a.workspaceTab == sectionPullRequests || a.newRequest.open {
		a.reloadChangeRequestsAfterAccessChange()
	}
	a.reloadIssuesAfterAccessChange()
	if a.hostingAccess.open && !a.hostingAccess.editing {
		// The configuration found for it by its server is ticked in the list.
		a.loadHostingAccess(a.hostingRepository())
	}
}

// hostedServer is where the open repository's requests are: the provider, the
// address of the server, and the project there.
func (a *app) hostedServer() (provider, server, project string) {
	if account, project, used := a.hostingProjectInUse(); used {
		return account.Provider, account.URL, project
	}
	provider, page := a.changeRequestRemoteProject()
	if provider == "" {
		provider = a.hostedProvider()
	}
	parsed, err := url.Parse(page)
	if page == "" || err != nil {
		return provider, "", ""
	}
	return provider, parsed.Scheme + "://" + parsed.Host, strings.Trim(parsed.Path, "/")
}

// hostingRouteEnvironment is what a way is told of the server, with the token
// only where this computer sends it itself.
func (a *app) hostingRouteEnvironment(route repository.HostingRoute) (provider string, env []string) {
	account, project, used := a.hostingProjectInUse()
	if !used {
		provider, server, project := a.hostedServer()
		if server == "" {
			return provider, nil
		}
		return provider, hostingLoginEnvironment(hostingAccount{Provider: provider, URL: server}, project)
	}
	if route != repository.HostingRouteMachine {
		if token, found, err := a.hostingToken(account); err == nil && found {
			return account.Provider, hostingEnvironment(account, token, project)
		}
	}
	return account.Provider, hostingLoginEnvironment(account, project)
}

// explainRoute says of a server that did not answer this computer that the
// repository's own machine may still reach it.
func (a *app) explainRoute(err error) error {
	var known *forge.AccessError
	if !errors.As(err, &known) || known.Hint != forge.HintUnreachable {
		return err
	}
	if _, elsewhere := a.repositoryMachineKind(); !elsewhere || a.hostingRouteInUse() != repository.HostingRouteHere {
		return err
	}
	return &forge.AccessError{Hint: forge.HintNotFromHere, Err: known.Err}
}

// checkHostingRoute asks the server who is signed in, by the way in use.
func (a *app) checkHostingRoute() {
	there := &a.gitReady.there
	session, ok := a.session.(hostingRoutes)
	if !ok || there.route.busy {
		return
	}
	route := a.hostingRouteInUse()
	provider, env := a.hostingRouteEnvironment(route)
	there.route = hostingRouteCheck{seq: there.route.seq + 1, busy: true}
	seq, machine, generation := there.route.seq, there.machine, a.generation
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		who, err := session.CheckHostingAccess(ctx, route, repository.PullRequestProvider(provider), env)
		a.update(func() {
			there := &a.gitReady.there
			if seq != there.route.seq || machine.key != there.machine.key || generation != a.generation {
				return
			}
			there.route.busy, there.route.done, there.route.who = false, err == nil, who
			if err != nil {
				there.route.problem = machineError(machine, a.explainRoute(forge.Explain(err)))
			}
		})
	}()
}

// adoptRemoteRepositorySettings copies what was kept for a repository on another
// machine by its folder alone, which repositories of several machines share, to
// its full address. Only one that was opened before has something there.
func (a *app) adoptRemoteRepositorySettings() {
	if !a.location.IsRemote() || strings.TrimSpace(a.snapshot.Root) == "" {
		return
	}
	key := a.remoteWebRepositoryKey()
	if !slices.ContainsFunc(a.recentRepositories, func(r recentRepository) bool { return cleanRecentPath(r.Path) == key }) {
		return
	}
	old := cleanRecentPath(a.snapshot.Root)
	set := &a.settings
	changed := adoptKey(&set.PinnedBranches, old, key)
	changed = adoptKey(&set.RecentCompareRefs, old, key) || changed
	changed = adoptKey(&set.CommitPatterns, old, key) || changed
	changed = adoptKey(&set.WorktreeSetups, old, key) || changed
	changed = adoptKey(&set.RemoteWebURLs, old, key) || changed
	changed = adoptKey(&set.HostingBindings, old, key) || changed
	changed = adoptKey(&set.IssueChoices, old, key) || changed
	changed = adoptKey(&set.RequestSearches, old, key) || changed
	if slices.Contains(set.HiddenIssuePages, old) && !slices.Contains(set.HiddenIssuePages, key) {
		set.HiddenIssuePages, changed = append(slices.Clone(set.HiddenIssuePages), key), true
	}
	if changed {
		a.saveSettings()
	}
}

func adoptKey[V any](entries *map[string]V, old, key string) bool {
	value, had := (*entries)[old]
	if _, has := (*entries)[key]; !had || has {
		return false
	}
	*entries = maps.Clone(*entries)
	(*entries)[key] = value
	return true
}

// remoteRepositoryKey names a repository on another machine with the machine.
func (a *app) remoteRepositoryKey(root string) (string, bool) {
	if !a.location.IsRemote() {
		return "", false
	}
	location := workspace.Location{Kind: a.location.Kind, ProfileID: a.location.ProfileID, Root: cmp.Or(root, a.location.Root)}
	key := location.String()
	return key, key != ""
}

// --- the part of the setup ---

func (a *app) machineHostingTab() {
	there := &a.gitReady.there
	setupHeading(tr("How this repository reaches its Git server"), tr("For its pull requests, issues and checks. Every repository keeps a choice of its own; Git itself always uses that machine's sign-ins."))
	type look struct {
		open                      bool
		provider, server, project string
		route                     repository.HostingRoute
		account                   string
		hasToken, off             bool
	}
	ui.DynamicOn(live(func() look {
		if a.session == nil {
			return look{}
		}
		l := look{open: true, route: a.hostingRouteInUse(), off: a.hostingAccessDisabled(a.remoteWebRepositoryKey())}
		l.provider, l.server, l.project = a.hostedServer()
		if account, used := a.hostingAccountInUse(); used {
			l.account = account.Name
			_, l.hasToken, _ = a.hostingToken(account)
		}
		return l
	}), func(l look) {
		machine := ui.Untrack(func() gitMachine { return there.machine })
		if !l.open {
			settingsNote(tr("Open a repository on that machine to choose."), 0)
			return
		}
		if l.server == "" {
			factRow(remotesIcon, tr("The app does not know its server yet"), tr("Add a remote, or a saved configuration with the server's address."), nil)
		} else {
			factRow(hostingProviderIcon(hostingProviderName(l.provider)), cmp.Or(l.project, hostingHostname(l.server)), hostingProviderName(l.provider)+" · "+l.server, func() {
				ui.Show(live(func() bool { return there.route.busy }), func() { ui.Spinner().Label(tr("Working")) })
				ui.Show(live(func() bool { return there.route.done }), func() {
					stateBadge(tr("Connected"), s.Palette.Success)
				})
				if !l.off || l.route == repository.HostingRouteMachine {
					stepButton(tr("Check the access"), plugIcon, false, a.checkHostingRoute).Tooltip(tr("Asks the server who is signed in")).
						Disabled(live(func() bool { return there.route.busy }))
				}
			})
			ui.Show(live(func() bool { return there.route.done }), func() {
				ui.Text(live(func() string {
					if there.route.who == "" {
						return tr("The server answers.")
					}
					return trf("Signed in as %s", there.route.who)
				})).Role(ui.RoleStatus).Style(smallText(1), s.TextColor(s.Palette.Success))
			})
			problemLine(func() string { return there.route.problem })
		}
		own := hasOwnTool(l.provider)
		tool := "gh"
		if l.provider == hostingProviderGitLab {
			tool = "glab"
		}
		ui.Column().Role(ui.RoleRadioGroup).Label(tr("How this repository reaches its Git server")).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
			ownText := trf("Runs %s there, with the account it is signed in to. No token leaves or passes this computer.", tool)
			if !own {
				ownText = trf("Not for %s, which has no tool that signs in on its own.", hostingProviderName(l.provider))
			}
			a.hostingRouteCard(repository.HostingRouteMachine, l.route, own, machine.icon(), tr("That machine's own sign-in"), ownText)
			a.hostingRouteCard(repository.HostingRouteThrough, l.route, true, hostingRouteIcon, tr("My saved configuration, from that machine"),
				tr("For a private server only that machine can reach. The token stays in this computer's keychain and nothing is installed there."))
			a.hostingRouteCard(repository.HostingRouteHere, l.route, true, computerIcon, tr("My saved configuration, from this computer"),
				tr("For a server this computer can reach itself, such as a public one."))
		})
		if l.route == repository.HostingRouteMachine {
			settingsNote(trf("Not signed in there yet? Run this on %s:", machine.name), 1)
			command := tool + " auth login"
			if host := hostingHostname(l.server); host != "" && host != "github.com" && host != "gitlab.com" {
				command += " --hostname " + host
			}
			a.machineCommand(command, true)
			if ui.Untrack(there.inContainer) {
				settingsNote(tr("The container forgets it when it is recreated."), 1)
			}
		} else {
			a.hostingRouteAccount(l.account, l.hasToken, l.off, own, tool)
			if l.route == repository.HostingRouteThrough && strings.HasPrefix(l.server, "http://") {
				hostingWarning(trf("This server speaks HTTP, not HTTPS, so %s and its network can read the token on its way. Use HTTPS if the server has it, or a token with few rights.", machine.name))
			}
		}
	})
}

// hostingRouteAccount names the saved configuration that a way uses.
func (a *app) hostingRouteAccount(account string, hasToken, off, own bool, tool string) {
	choose := func(label string) func() {
		return func() {
			stepButton(label, settingsIcon, false, func() { a.chooseGitMachine(false); a.chooseGitReadyTab(gitReadyHosting) })
		}
	}
	switch {
	case off:
		factRow(settingsIcon, tr("No configuration is applied"), tr("Choose one for this repository first."), choose(tr("Choose")))
	case account != "" && (hasToken || !own):
		text := tr("The configuration this repository uses")
		if !hasToken {
			text = tr("It has no token, so only what is public can be read.")
		}
		factRow(settingsIcon, account, text, choose(tr("Change")))
	case account != "":
		factRow(settingsIcon, account, trf("It has no token, so the sign-in of %s on this computer is used.", tool), choose(tr("Change")))
	case own:
		factRow(settingsIcon, tr("No saved configuration"), trf("The sign-in of %s on this computer is used.", tool), choose(tr("Add or choose")))
	default:
		factRow(settingsIcon, tr("No saved configuration"), tr("Without one, only what is public can be read."), choose(tr("Add or choose")))
	}
}

func hostingWarning(text string) {
	ui.Row().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9), s.Padding(9, 12), tintedChip(s.Palette.Warning, 0.08, 0.35), cockpitRadius(2)).Children(func() {
		ui.Icon(warningIcon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.Warning))
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), smallText(1))
	})
}

func (a *app) hostingRouteCard(route, used repository.HostingRoute, possible bool, icon *ui.SVG, title, text string) {
	chosen := route == used
	card := navButtonBase().Role(ui.RoleRadio).Checked(chosen).Label(title).Disabled(!possible).
		OnClick(handler(func() { a.chooseHostingRoute(route) }))
	look := s.Of(s.Background(s.Transparent), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)))
	if chosen {
		tint := s.Of(s.Background(s.Palette.Success.Alpha(0.14)), s.BorderColor(s.Palette.Success.Alpha(0.5)))
		look = s.Of(tint, s.Checked(tint, s.TextColor(s.Palette.Text)), s.Hover(s.Background(s.Palette.Success.Alpha(0.2))))
	}
	card.Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(11), s.Padding(10, 12), s.BorderWidth(1), cockpitRadius(3), look)
	card.Children(func() {
		settingsBadge(icon, 34, 17, 2, 0.12)
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold))
			settingsNote(text, 1)
		})
		if chosen {
			ui.Icon(checkCircleIcon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(s.Palette.Success))
		}
	})
}

// otherMachineNotice tells, among the configurations of this computer, that the
// open repository is on another machine, and what they do for it.
func (a *app) otherMachineNotice() {
	there := &a.gitReady.there
	type look struct {
		shown bool
		route repository.HostingRoute
	}
	ui.DynamicOn(live(func() look {
		_, elsewhere := a.repositoryMachineKind()
		if !elsewhere || a.session == nil {
			return look{}
		}
		return look{true, a.hostingRouteInUse()}
	}), func(l look) {
		if !l.shown {
			return
		}
		name := ui.Untrack(func() string { return there.machine.name })
		title, text := trf("The open repository is on %s", name), tr("It uses the configuration chosen below, from this computer.")
		switch l.route {
		case repository.HostingRouteMachine:
			text = tr("It uses that machine's own sign-in, so choosing a configuration below changes no sign-in for it.")
		case repository.HostingRouteThrough:
			text = tr("It uses the configuration chosen below, and connects from that machine.")
		}
		factRow(ui.Untrack(func() *ui.SVG { return there.machine.icon() }), title, text, func() {
			stepButton(tr("Change the way"), hostingRouteIcon, false, func() { a.chooseGitMachine(true); a.chooseGitReadyTab(gitReadyHosting) })
		})
	})
}
