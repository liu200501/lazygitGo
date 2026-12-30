package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// foldedSection is a heading that shows and hides what is under it.
func (a *app) foldedSection(title string, open *bool, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
		head := navButtonBase().Label(tr(title)).OnClick(handler(func() { *open = !*open }))
		head.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(9, 12), cornerRadius(7),
			s.Hover(s.Background(s.Palette.SurfaceHover)))
		head.Children(func() {
			ui.DynamicOn(live(func() bool { return *open }), func(shown bool) {
				icon := chevronRightIcon
				if shown {
					icon = chevronDownIcon
				}
				ui.Icon(icon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			})
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		})
		ui.Show(live(func() bool { return *open }), func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(4, 12, 10)).Children(body)
		}, nil)
	})
}

// hostingSettingRow keeps the form compact: explanations live in an info
// badge instead of permanently taking several lines beside each control.
func hostingSettingRow(label, explanation string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(42)).Children(func() {
		ui.Box().Style(s.Width(154)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Shrink(1), s.MinWidth(0))
				ui.Box().Style(s.NoShrink(true)).Children(func() { cacheInfoBadge(label, explanation) })
			})
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}

// hostingAccessEditorModal adds or edits one configuration, over the list.
func (a *app) hostingAccessEditorModal() {
	state := &a.hostingAccess
	title := func() string {
		if state.profileID == "" {
			return "Add Git host"
		}
		return "Edit Git host"
	}
	a.hostingDialog(func() bool { return state.open && state.editing }, 580, title, a.closeHostingAccessEditor, func() {
		ui.DynamicOn(live(func() string { return state.profileID }), func(string) {
			a.hostingAccessHeader(title(), "Close editor and return to configurations", a.closeHostingAccessEditor)
			ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true)).Children(a.hostingAccessEditor)
			})
		})
	})
}

// hostingDialog is the frame of the editors. Escape and a press outside close
// only the dialog on top.
func (a *app) hostingDialog(shown func() bool, width float32, title func() string, dismiss func(), content func()) {
	modalOverlay(shown, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		leave := handler(func() {
			if a.confirm == nil {
				dismiss()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, leave)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title()))
			panel.Style(s.Width(width), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			pressOnBackdrop(back, panel, leave)
			panel.Children(content)
		})
	})
}

func (a *app) hostingAccessHeader(title, closeTooltip string, closeAction func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(settingsIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(tr("The token is kept in your system keychain, not in settings.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton(closeTooltip, "Escape", closeIcon, nil, closeAction)
	})
}

// hostingNoneAppliedWarning is shown while saved configurations exist but this
// repository uses none of them.
const hostingNoneAppliedWarning = "No configuration is applied to this repository. Pull requests, Open on remote and the remote's web links may not work until you select one."

// hostingAccessList is the saved configurations, one card each. Tokens are in the
// keychain rather than in settings.
func (a *app) hostingAccessList() {
	state := &a.hostingAccess
	note := func(color s.Color, text func() string) {
		ui.Show(live(func() bool { return text() != "" }), func() {
			ui.Text(live(text)).Style(s.TextColor(color), smallText(1))
		})
	}
	note(s.Palette.Danger, func() string { return state.err })
	note(s.Palette.TextMuted, func() string { return state.notice })
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		bound, has := a.hostingBindingForRepository(state.repoKey)
		fmt.Fprint(&key, state.repoKey, has, bound.ProfileID, a.session != nil, len(a.snapshot.Remotes))
		for _, account := range a.settings.HostingAccounts {
			fmt.Fprint(&key, "|", account.ID, account.Name, account.Provider, account.URL, a.hostingAccountFitsRepository(account))
		}
		return key.String()
	}), func(string) { a.hostingAccessCards() })
}

func (a *app) hostingAccessCards() {
	state := &a.hostingAccess
	rounded := func(add float32) s.Attr {
		return themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + add)) })
	}
	if state.repoKey != "" && a.session != nil && len(a.snapshot.Remotes) == 0 &&
		state.repoKey == hostingBindingKey(a.remoteWebRepositoryKey()) {
		ui.Text(tr("This repository has no remote yet. A configuration chosen now applies once you add one.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	}
	bound, hasBinding := a.hostingBindingForRepository(state.repoKey)
	if len(a.settings.HostingAccounts) > 0 {
		setupHeading(tr("Saved configurations"), "")
	}
	if state.repoKey != "" && len(a.settings.HostingAccounts) > 0 {
		hint := "Click a configuration to switch this repository to it, or add a new one."
		if !hasBinding && state.repoKey == hostingBindingKey(a.hostingRepository()) && a.hostingRouteInUse() == repository.HostingRouteMachine {
			// It signs in on its own machine.
			hint = ""
		} else if !hasBinding {
			// Nothing is applied: pull requests, Open on remote and the remote's
			// web links have no server or token to use, so say so up front.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Background(s.Palette.Danger.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), rounded(0)).Children(func() {
				ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger), s.NoShrink(true))
				ui.Text(tr(hostingNoneAppliedWarning)).Style(s.Grow(1), s.MinWidth(0))
			})
			hint = "Select a configuration for this repository by clicking it, or add a new one."
		}
		if hint != "" {
			ui.Text(tr(hint)).Style(s.TextColor(s.Palette.Accent), smallText(1))
		}
	}
	if len(a.settings.HostingAccounts) == 0 {
		return // The card above says how to add one.
	}
	ui.Column().Label(tr("Git hosting list")).Style(s.Width(s.Fill), s.Gap(8), s.NoShrink(true)).Children(func() {
		for _, account := range a.settings.HostingAccounts {
			// The card's own configuration is kept, not looked up again by ID, so a
			// button always shares the configuration of the card it sits on.
			account := account
			selected := hasBinding && bound.ProfileID == account.ID
			hostMatch := a.hostingAccountFitsRepository(account)
			selectionTooltip := tr("Click to select this configuration")
			if selected {
				selectionTooltip = tr("Click to deselect this configuration")
			}
			// With a repository open, only the configuration it uses has a
			// background; the others are bare until pointed at.
			var item ui.Element
			look := s.Of(s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderColor(s.Palette.Border))
			if state.repoKey != "" {
				item = navButtonBase().Role(ui.RoleCheckBox).Checked(selected).
					Label(trf("Use configuration %s", account.Name)).Tooltip(selectionTooltip).
					OnClick(handler(func() { a.toggleHostingBinding(account.ID) }))
				look = s.Of(s.Background(s.Transparent), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)))
				if selected {
					chosen := s.Of(s.Background(s.Palette.Success.Alpha(0.14)), s.BorderColor(s.Palette.Success.Alpha(0.5)))
					hover := s.Hover(s.Background(s.Palette.Success.Alpha(0.2)))
					look = s.Of(chosen, s.Checked(chosen, s.TextColor(s.Palette.Text)), hover)
				}
			} else {
				item = ui.Row()
			}
			item.Style(s.Width(s.Fill), s.Gap(0), s.Align(s.Stretch), s.NoShrink(true), s.BorderWidth(1), s.Overflow(s.Clip), rounded(3), look)
			item.Children(func() {
				if state.repoKey != "" {
					bar := s.Transparent
					if selected {
						bar = s.Palette.Success
					}
					ui.Box().Style(s.Width(4), s.NoShrink(true), s.AlignSelf(s.Stretch), s.Background(bar))
				}
				a.hostingAccessCard(account, selected, hostMatch, selectionTooltip)
			})
		}
	})
}

func (a *app) hostingAccessCard(account hostingAccount, selected, hostMatch bool, selectionTooltip string) {
	state := &a.hostingAccess
	rounded := func(add float32) s.Attr {
		return themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + add)) })
	}
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(11, 12)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(s.Palette.Accent.Alpha(0.12)), rounded(2)).Children(func() {
			ui.Icon(hostingProviderIcon(hostingProviderName(account.Provider))).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			nameTooltip := account.Name
			summary := hostingProviderName(account.Provider) + " · " + hostingHostname(account.URL)
			summaryTooltip := summary
			if state.repoKey != "" {
				nameTooltip, summaryTooltip = selectionTooltip, selectionTooltip
			}
			ui.Text(account.Name).Tooltip(nameTooltip).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(summary).Tooltip(summaryTooltip).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.MinWidth(0))
			if state.repoKey != "" {
				// Every card keeps this third line so a warning never makes one
				// taller than the others.
				warning, color := "\u00a0", s.Palette.TextMuted
				if !hostMatch && !selected {
					warning, color = tr("Different host from this repository"), s.Palette.Danger
				}
				ui.Text(warning).Style(s.TextColor(color), smallText(2), s.SingleLine(true), s.MinWidth(0))
			}
		})
		usageLabel := trf("Repositories using %s", account.Name)
		usage := navButtonBase().Label(usageLabel).Tooltip(usageLabel).OnClick(handler(func() {
			if state.usageID == account.ID {
				state.usageOpen = !state.usageOpen
			} else {
				state.usageID, state.usageOpen = account.ID, true
			}
		}))
		usage.Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), rounded(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
		usage.Children(func() { ui.Icon(selectCommitsIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text)) })
		open := bindFunc(func() bool { return state.usageID == account.ID && state.usageOpen }, func(shown bool) {
			state.usageOpen = shown
			if !shown {
				state.usageID = ""
			}
		})
		ui.Popover(usage, open, func(ui.Element) { a.hostingRepositoryUsagePopover(account) })
		services := currentServices()
		action := func(format string, icon *ui.SVG, run func()) {
			label := trf(format, account.Name)
			flatIconButton(label, label, icon, 14, 6, nil, run)
		}
		action("Copy configuration %s", copyIcon, func() { a.copyHostingProfile(account, services) })
		action("Export configuration %s", exportIcon, func() { a.exportHostingProfile(account) })
		action("Edit configuration %s", editIcon, func() { a.selectHostingProfile(account.ID) })
		action("Delete configuration %s", trashIcon, func() { a.confirmDeleteHostingProfile(account.ID) })
	})
}

func (a *app) hostingRepositoryUsagePopover(account hostingAccount) {
	repositories := a.hostingRepositories(account.ID)
	ui.Column().Style(s.Width(310), s.Gap(8), s.Padding(5)).Children(func() {
		ui.Text(trf("Repositories using %s", account.Name)).Style(s.FontWeight(s.Bold), s.Padding(3, 5))
		if len(repositories) == 0 {
			ui.Text(tr("No repositories use this configuration.")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(8, 5))
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(220)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.NoShrink(true)).Children(func() {
				for _, repository := range repositories {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 5)).Children(func() {
						ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(repository.Name).Tooltip(repository.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							ui.Text(repository.Path).Tooltip(repository.Path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					})
				}
			})
		})
	})
}

func (a *app) hostingAccessEditor() {
	state := &a.hostingAccess
	if state.profileID != "" {
		a.hostingAccessForm()
		return
	}
	// A new configuration can be typed in the form, or pasted as JSON.
	a.hostingModeTabs()
	ui.DynamicOn(live(func() bool { return state.jsonMode }), func(asJSON bool) {
		if asJSON {
			a.hostingJSONEditor()
		} else {
			a.hostingAccessForm()
		}
	})
}

func (a *app) hostingProviderSelect() {
	state := &a.hostingAccess
	chosen := bindFunc(func() string { return hostingProviderName(state.provider) }, func(name string) {
		if next := hostingProviderForName(name); next != "" {
			state.provider = next
		}
	})
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	selects := ui.SelectBase(chosen)
	selects.Trigger.Label(tr("Hosting provider")).Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Align(s.Center),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
	selects.Trigger.Children(func() {
		ui.DynamicOn(chosen.Get, func(name string) {
			ui.Icon(hostingProviderIcon(name)).Style(s.FontSize(15))
			ui.Text(name).Style(s.Grow(1))
			ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
	recordedInput(selects.Trigger)
	selects.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		for _, name := range []string{"GitLab", "GitHub", "Bitbucket", "Gitea", "Gerrit"} {
			item := selects.Item(name).Label(name)
			item.Style(s.Padding(7, 10), s.Gap(8), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Focused(s.Background(s.Palette.SurfaceHover)))
			item.Children(func() {
				ui.Icon(hostingProviderIcon(name)).Style(s.FontSize(15))
				ui.Text(name).Style(s.SingleLine(true))
			})
		}
	})
}

func (a *app) hostingAccessForm() {
	state := &a.hostingAccess
	field := func(label string, value *string, placeholder func() string) ui.Element {
		input := textInput(bind(value)).Placeholder(live(placeholder))
		return recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
	}
	fixed := func(placeholder string) func() string { return func() string { return tr(placeholder) } }
	hostingSettingRow("Provider", "Choose the GitHub, GitLab, Bitbucket, Gitea or Gerrit server type", a.hostingProviderSelect)
	hostingSettingRow("Configuration name", "A unique, memorable name for this saved account and token", func() {
		field("Configuration name", &state.name, func() string {
			return defaultHostingProfileName(hostingAccount{Provider: state.provider, URL: state.url})
		}).AutoFocus()
	})
	// The hints and examples follow the provider.
	ui.DynamicOn(live(func() string { return string(state.provider) }), func(string) {
		serverHint, serverPlaceholder := "For example https://gitlab.example.com", "https://gitlab.example.com"
		projectHint, projectPlaceholder := "Optional: enter group/project, or leave empty to use each repository's remote", "group/project"
		if state.provider == hostingProviderBitbucket {
			serverHint, serverPlaceholder = "https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address", "https://bitbucket.example.com"
			projectHint, projectPlaceholder = "Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote", "workspace/repository"
		}
		if state.provider == hostingProviderGitea {
			serverHint, serverPlaceholder = "Your Gitea or Forgejo address, such as https://codeberg.org", "https://gitea.example.com"
			projectHint, projectPlaceholder = "Optional: enter owner/repository, or leave empty to use each repository's remote", "owner/repository"
		}
		if state.provider == hostingProviderGerrit {
			serverHint, serverPlaceholder = "Your Gerrit web address; keep a context path such as /gerrit", example("https://review.example.com/gerrit")
			projectHint, projectPlaceholder = "Optional: enter the full Gerrit project path, or leave empty to use each repository's remote", example("platform/project")
		}
		hostingSettingRow("Server address", serverHint, func() { field("Server address", &state.url, fixed(serverPlaceholder)) })
		hostingSettingRow("Project", projectHint, func() { field("Project path", &state.project, fixed(projectPlaceholder)) })
	})
	ui.Show(live(func() bool { return state.provider == hostingProviderGerrit }), func() {
		hostingSettingRow("Username", "Gerrit account for HTTP authentication; leave it and the token empty for anonymous reads", func() {
			field("Username", &state.username, fixed(example("alice")))
		})
	})
	hostingSettingRow("Remote host", "Optional: use this when the Git remote has another host name, such as git.example.com", func() {
		field("Git remote host", &state.alias, fixed("git.example.com"))
	})
	for i := range state.webRemotes {
		label := "Web address"
		if len(state.webRemotes) > 1 {
			label = "Web · " + state.webRemotes[i].name
		}
		hostingSettingRow(label, "Optional: the repository page used by Open on remote and Copy web URL. Leave it empty to derive it from the Git remote", func() {
			input := textInput(bind(&state.webRemotes[i].url)).Placeholder(tr("https://git.example.com/group/project"))
			recordedField(input.Element).Label(trf("Web address of remote %s", state.webRemotes[i].name)).Style(s.Grow(1))
		})
	}
	type tokenShape struct {
		hint            string
		shown, hasToken bool
	}
	ui.DynamicOn(live(func() tokenShape {
		hint := "Optional: paste a personal access token. read_api is enough to browse; commenting and merging need api. Leave it empty to use the login of gh or glab"
		if state.provider == hostingProviderBitbucket {
			hint = "Bitbucket has no CLI login, so add a token. Cloud: email:API token that can read repositories and pull requests to browse, and write them to comment and merge. Data Center: an HTTP access token with repository read to browse, or repository write to comment and merge"
		}
		if state.provider == hostingProviderGitea {
			hint = "Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge"
		}
		if state.provider == hostingProviderGerrit {
			hint = "Optional: use a Gerrit access token or legacy HTTP password from your account settings. Anonymous public reads need neither a username nor a token"
		}
		if state.hasToken {
			hint = "A token is saved. It is hidden until you press the eye"
		}
		return tokenShape{hint, state.showToken, state.hasToken}
	}), func(now tokenShape) {
		hostingSettingRow("Access token", now.hint, func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(4)).Children(func() {
				input := textInput(bind(&state.token)).Placeholder(tr("Optional · not stored in settings"))
				if !now.shown {
					input.Password(true)
				}
				recordedField(input.Element).Label(tr("Access token")).Style(s.Grow(1))
				eye, tip := eyeIcon, "Show token"
				if now.shown {
					eye, tip = eyeOffIcon, "Hide token"
				}
				iconButton(tip, tip, eye, nil, func() { state.showToken = !state.showToken })
				iconButton("Copy token", "Copy the token", copyIcon, func() bool { return strings.TrimSpace(state.token) == "" },
					func() { a.notifyCopied(a.services, "access token", strings.TrimSpace(state.token)) })
			})
		})
	})
	note := func(style s.Attr, text func() string) {
		ui.Show(live(func() bool { return text() != "" }), func() {
			ui.Text(live(text)).Style(smallText(1), style)
		})
	}
	muted := s.TextColor(s.Palette.TextMuted)
	note(muted, func() string {
		if count := a.hostingBindingCount(state.profileID); count > 0 {
			return trf("Used by %d repositories; changes apply to all of them.", count)
		}
		return ""
	})
	ui.Text(tr("For repositories on this computer. One on another machine uses it as chosen under Git hosting of that machine.")).Style(muted, smallText(1))
	note(s.TextColor(s.Palette.Danger), func() string { return state.err })
	note(s.Dynamic(func() s.Attr {
		trackUI()
		if state.noticeOK {
			return s.TextColor(s.Palette.Success)
		}
		return muted
	}), func() string { return state.notice })
	busy := func() bool { return state.busy }
	// Checking and removing the token sit on the left, the way out of the
	// dialog on the right.
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			iconTextButtonState("Test connection", "Check the server and token", plugIcon, false, busy, a.testHostingAccess)
			ui.Show(live(func() bool { return state.hasToken }), func() {
				iconTextButtonState("Remove token", "Delete the saved token from the keychain", trashIcon, false, busy, a.removeHostingToken)
			})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			a.hostingCancelButton()
			saveLabel := "Save"
			if state.repoKey != "" {
				saveLabel = "Save & use"
			}
			confirmTextButton(saveLabel, "Save the configuration and token, using it for this repository when one is selected", false, busy, a.saveHostingAccess)
		})
	})
}

func (a *app) hostingCancelButton() {
	cancel := compactTextButton(dialogSecondaryButton("")).Label(tr("Cancel")).
		Tooltip(tr("Return to configurations without saving")).OnClick(handler(a.closeHostingAccessEditor))
	cancel.Style(s.Gap(6))
	cancel.Children(func() {
		ui.Icon(closeIcon).Style(s.FontSize(14))
		ui.Text(tr("Cancel"))
	})
}

// hostingModeTabs switches the add dialog between the form and a box for a
// configuration pasted as JSON.
func (a *app) hostingModeTabs() {
	state := &a.hostingAccess
	ui.Column().Role(ui.RoleGroup).Label(tr("Add a configuration")).Style(s.Width(s.Fill)).Children(func() {
		active := bindFunc(func() int {
			if state.jsonMode {
				return 1
			}
			return 0
		}, func(index int) {
			state.jsonMode = index == 1
			state.err, state.notice = "", ""
		})
		tabs := ui.TabsBase(active)
		recordedInput(tabs.List)
		tabs.List.Style(s.Gap(2), s.Padding(1, 0, 5, 0))
		tabs.List.Children(func() {
			for index, name := range []string{"Form", "JSON"} {
				tab := tabs.Tab().Label(tr(name))
				tab.Style(s.Gap(6), s.Padding(5, 14), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
					s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.Surface)))
				tab.Children(func() {
					icon := editIcon
					if index == 1 {
						icon = fileBracesIcon
					}
					ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr(name)).Style(s.SingleLine(true))
				})
			}
		})
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
	})
}

// hostingJSONEditor takes a configuration pasted as JSON, in the file format
// Export and Copy make, and adds and applies it as a new configuration.
func (a *app) hostingJSONEditor() {
	state := &a.hostingAccess
	ui.Text(tr("Paste a configuration as JSON. It is checked, added as a new configuration and applied at once.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	a.jsonEditor(&state.jsonText, tr("Configuration JSON"), nil, s.Height(230))
	ui.Show(live(func() bool { return strings.TrimSpace(state.jsonText) == "" }), func() {
		ui.Text(tr("Example")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.Text(hostingJSONExample()).Style(s.TextColor(s.Palette.TextMuted), s.Font("monospace"), smallText(1))
	})
	ui.Show(live(func() bool { return state.err != "" }), func() {
		ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		a.jsonFormatButton(&state.jsonText)
		ui.Spacer()
		a.hostingCancelButton()
		confirmTextButton("Apply", "Check the JSON, add it as a new configuration and apply it", false,
			func() bool { return strings.TrimSpace(state.jsonText) == "" || state.busy }, a.applyHostingJSON)
	})
}

// applyHostingJSON checks the pasted text with the same rules as an imported
// file, then adds and applies what it holds.
func (a *app) applyHostingJSON() {
	state := &a.hostingAccess
	imports, err := parseHostingTransfer([]byte(state.jsonText))
	if err != nil {
		state.err = safeError(err)
		return
	}
	state.jsonText = ""
	a.addImportedHostingProfiles(imports)
}

// hostingJSONExample is the shape the JSON box asks for. It is built, not
// written as one literal, because it is sample data and not text to translate.
func hostingJSONExample() string {
	return strings.Join([]string{
		"{",
		`  "provider": "gitlab",`,
		`  "url": "https://gitlab.example.com",`,
		`  "token": "…"`,
		"}",
	}, "\n")
}
