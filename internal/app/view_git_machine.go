package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/gitmachine"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

var computerIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="16" height="12" rx="2"/><path d="M2 20h20"/></svg>`))

// gitMachineSwitch chooses between this computer and the workspace's machine.
func (a *app) gitMachineSwitch() {
	there := &a.gitReady.there
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(4), settingsCard(0.55, 3)).Children(func() {
		option := func(label string, icon *ui.SVG, remote bool) {
			chosen := func() bool { trackUI(); return there.chosen == remote }
			settingsOptionButton("", chosen).Label(label).AccessSelected(chosen).
				Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Icon(icon).Style(s.FontSize(15), s.NoShrink(true))
				ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}).OnClick(handler(func() { a.chooseGitMachine(remote) }))
		}
		machine := ui.Untrack(func() gitMachine { return there.machine })
		option(tr("This computer"), computerIcon, false)
		option(machine.name, machine.icon(), true)
	})
}

func (a *app) machineCheckAgain() {
	there := &a.gitReady.there
	stepButton(tr("Check again"), refreshIcon, false, a.readGitMachine).Tooltip(tr("Read the machine again")).
		Disabled(live(func() bool { return there.reading }))
}

// withMachine builds body once the machine was read, and says why while it was not.
func (a *app) withMachine(body func(state gitmachine.State, machine gitMachine)) {
	there := &a.gitReady.there
	type look struct {
		read, reading bool
		problem       string
		state         gitmachine.State
	}
	ui.DynamicOn(live(func() look { return look{there.read, there.reading && !there.read, there.readError, there.state} }), func(l look) {
		machine := ui.Untrack(func() gitMachine { return there.machine })
		switch {
		case l.problem != "":
			factRow(machine.icon(), trf("%s cannot be read", machine.name), "", a.machineCheckAgain)
			problemLine(func() string { return there.readError })
		case !l.read:
			factRow(machine.icon(), trf("Looking at %s…", machine.name), "", func() { ui.Spinner().Label(tr("Working")) })
		default:
			body(l.state, machine)
		}
	})
}

func (a *app) machineGitTab() {
	a.withMachine(func(state gitmachine.State, machine gitMachine) {
		info := repository.GitInfo{Installed: true, Version: state.Version, VersionKnown: state.VersionKnown}
		old := state.VersionKnown && state.Version.Less(repository.MinimumGitVersion)
		switch {
		case state.Ready():
			factRow(gitIcon, gitVersionText(info), state.Git, func() {
				if old {
					stateBadge(tr("Needs an upgrade"), s.Palette.Warning)
				} else {
					stateBadge(tr("Ready"), s.Palette.Success)
				}
				a.machineCheckAgain()
			})
			if old {
				settingsNote(trf("%s is old; some features need %s or newer.", gitVersionText(info), repository.MinimumGitVersion), 1)
			}
		case state.Git != "":
			factRow(gitIcon, tr("Git does not start"), state.Git, a.machineCheckAgain)
			settingsNote(repository.RedactSecrets(state.Problem), 1)
			a.machineInstall(state)
		default:
			factRow(gitIcon, tr("Git is not installed"), machine.name, a.machineCheckAgain)
			settingsNote(tr("The files are on that machine, so Git has to be there too. The Git of this computer is not used for them."), 1)
			a.machineInstall(state)
		}
		system := state.System
		if system == "" {
			system = tr("Unknown system")
		}
		account := ""
		if state.User != "" {
			account = trf("Account %s", state.User)
		}
		factRow(machine.icon(), system, account, nil)
	})
}

// machineInstall is the command that brings Git, for the user to run.
func (a *app) machineInstall(state gitmachine.State) {
	command, allowed := state.InstallCommand()
	if command == "" {
		settingsNote(tr("No package manager the app knows was found there. The Git site lists the ways to install it."), 1)
		ui.Row().Children(func() { a.gitDownloadButton(false) })
		return
	}
	setupHeading(tr("Install it with"), "")
	a.machineCommand(command, allowed)
	if !allowed {
		settingsNote(tr("This account cannot install programs there. Give the command to an administrator, or run it as root."), 1)
	}
	if ui.Untrack(a.gitReady.there.inContainer) {
		settingsNote(tr("What you install is gone when the container is recreated. Add Git to its image to keep it."), 1)
	}
}

// machineCommand is a command for a terminal there, which can be opened with it.
func (a *app) machineCommand(command string, typed bool) {
	installCommandLine(a, command)
	if !typed || ui.Untrack(func() bool { return a.state != stateReady }) {
		return
	}
	ui.Row().Children(func() {
		stepButton(tr("Put it in a terminal"), terminalIcon, true, func() { a.typeMachineCommand(command) }).
			Tooltip(tr("Opens a terminal on that machine with the command typed. Press Enter there to run it."))
	})
}

func (a *app) machineIdentityTab() {
	there := &a.gitReady.there
	a.withMachine(func(state gitmachine.State, machine gitMachine) {
		if !state.Ready() {
			settingsNote(trf("Install Git on %s first. The name and email are kept in its configuration.", machine.name), 0)
			return
		}
		setupHeading(tr("Default author there"), tr("Commits made there use the configuration of that machine, not of this computer."))
		if state.Name == "" && state.Email == "" {
			factRow(identityIcon, tr("No name and email yet"), machine.name, func() { stateBadge(tr("Not set"), s.Palette.Warning) })
		} else {
			factRow(identityIcon, authorText(state.Name, state.Email), machine.name, func() {
				if state.Name == "" || state.Email == "" {
					stateBadge(tr("Incomplete"), s.Palette.Warning)
				}
			})
		}
		ui.Show(live(func() bool {
			own := a.userBanner.source
			return a.session != nil && a.userBanner.read && own.Email != "" && (own.Email != state.Email || own.Name != state.Name)
		}), func() {
			ui.Text(live(func() string {
				return trf("The open repository does not use it: it commits as %s.", a.userBanner.source.Email)
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		setupHeading(tr("Change it"), "")
		ui.DynamicOn(live(func() (own [4]gitidentity.Author) {
			count := 0
			for _, identity := range a.identity.set.Identities {
				author := gitidentity.Author{Name: identity.Name, Email: identity.Email}
				if author.Name != "" && author.Email != "" && (author.Name != there.name || author.Email != there.email) &&
					count < len(own) && !slices.Contains(own[:count], author) {
					own[count] = author
					count++
				}
			}
			return own
		}), func(own [4]gitidentity.Author) {
			if own[0].Email == "" {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				settingsNote(tr("From this computer:"), 1)
				for _, author := range own {
					if author.Email == "" {
						break
					}
					stepButton(author.Email, identityIcon, false, func() { there.name, there.email, there.formError = author.Name, author.Email, "" }).
						Label(trf("Use %s", author.Email)).Tooltip(authorText(author.Name, author.Email)).Style(s.MaxWidth(s.Percent(100)))
				}
			})
		})
		authorFields(&there.name, &there.email, a.saveMachineAuthor)
		if ui.Untrack(there.inContainer) {
			settingsNote(tr("The container forgets it when it is recreated."), 1)
		}
		problemLine(func() string { return there.formError })
		ui.Row().Children(func() {
			navPrimaryButton(tr("Save there…")).Disabled(live(func() bool {
				return there.saving || there.name == state.Name && there.email == state.Email
			})).OnClick(handler(a.saveMachineAuthor))
		})
	})
}

func (a *app) machinePushTab() {
	there := &a.gitReady.there
	a.withMachine(func(state gitmachine.State, machine gitMachine) {
		setupHeading(tr("Can this repository push from there?"), tr("Signs in to the server the way a push from that machine does, and asks for the right to push. Nothing is sent."))
		switch {
		case !state.Ready():
			settingsNote(trf("Install Git on %s first.", machine.name), 0)
			return
		case ui.Untrack(func() bool { return a.session == nil }):
			settingsNote(tr("Open a repository on that machine to check it."), 0)
			return
		}
		remotes := ui.Untrack(func() []string {
			var names []string
			for _, remote := range a.snapshot.Remotes {
				names = append(names, remote.Name)
			}
			return names
		})
		if len(remotes) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, name := range slices.Insert(remotes, 0, "") {
					label := name
					if name == "" {
						label = tr("As Git chooses")
					}
					chosen := func() bool { trackUI(); return there.remote == name }
					settingsOptionButton(label, chosen).AccessSelected(chosen).OnClick(handler(func() { a.choosePushRemote(name) }))
				}
			})
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			navPrimaryButton(tr("Check pushing")).Disabled(live(func() bool { return there.checking })).OnClick(handler(a.checkMachinePush))
			ui.Show(live(func() bool { return there.checking }), func() {
				ui.Spinner().Label(tr("Working"))
				settingsNote(tr("Connecting…"), 1)
			})
		})
		problemLine(func() string { return there.pushError })
		ui.DynamicOn(live(func() *gitmachine.Push { return there.pushed }), func(push *gitmachine.Push) {
			if push != nil {
				a.machinePushResult(*push, machine)
			}
		})
	})
}

func (a *app) machinePushResult(push gitmachine.Push, machine gitMachine) {
	color, icon := s.Palette.Warning, warningIcon
	switch push.Outcome {
	case gitmachine.CanPush, gitmachine.CanRead:
		color, icon = s.Palette.Success, checkCircleIcon
	case gitmachine.ChangedHost, gitmachine.Unreachable, gitmachine.Failed:
		color, icon = s.Palette.Danger, errorIcon
	}
	title, advice := machinePushText(push, machine)
	ui.Column().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(10, 12), tintedChip(color, 0.07, 0.3), cockpitRadius(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(color))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold))
				if advice != "" {
					ui.Text(advice).Style(smallText(1))
				}
			})
		})
		if push.URL != "" {
			ui.Text(push.Remote+" · "+push.URL).Tooltip(push.URL).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
		}
		if push.Fingerprint != "" && (push.Outcome == gitmachine.UnknownHost || push.Outcome == gitmachine.ChangedHost) {
			ui.Text(push.Fingerprint).Style(s.Font("monospace"), smallText(1))
		}
		if push.Outcome == gitmachine.UnknownHost {
			if command := push.SignInCommand(); command != "" {
				a.machineCommand(command, true)
			}
			a.pageButton(tr("See the published ones"), fingerprintsPage(push.Host))
		}
		if push.SSH && (push.Outcome == gitmachine.KeyRefused || push.Outcome == gitmachine.NoKey) {
			a.pageButton(tr("Open the SSH keys page"), sshKeysPage(push.Host))
		}
		if push.Detail != "" {
			ui.Text(push.Detail).Style(s.Font("monospace"), smallText(2), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		}
	})
}

func (a *app) pageButton(label, page string) {
	if page == "" || a.openExternalURL == nil {
		return
	}
	ui.Row().Children(func() {
		stepButton(label, externalLinkIcon, false, func() { a.openExternalURL(page) }).Tooltip(page)
	})
}
