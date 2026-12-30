package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"path"
	"slices"
	"strings"
)

func (a *app) sshProfileSettings() {
	settingsSection(func() {
		settingsGroup(remotesIcon, "SSH profiles", "Remote Git workspaces, without credentials in settings")
		a.sshProfileList()
	})
}

func (a *app) sshProfileList() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(tr("Passwords and key passphrases use the system keychain when available.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		iconTextButton("Add SSH profile", "Create an SSH connection profile", plusIcon, false, func() {
			a.openSSHProfileForm("")
		})
	})
	ui.Show(live(func() bool { return len(a.settings.SSHProfiles) == 0 }), func() {
		ui.Column().Style(s.Gap(7), s.Padding(24), s.Align(s.Center), s.Background(s.Palette.Surface.Alpha(0.55)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.BorderStyle(s.Dashed),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 5)) })).Children(func() {
			ui.Icon(remotesIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
			ui.Text(tr("No SSH profiles yet")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Add a host to open a Git folder on it from Home.")).
				Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
	})
	ui.For(a.sshProfilesNow, sshProfileRowKey, func(profile sshworkspace.Profile) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(11, 12), s.NoShrink(true),
			s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
			ui.Box().Style(s.Width(34), s.Height(34), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
				ui.Icon(remotesIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(profile.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(sshProfileSummary(profile)).Tooltip(sshProfileSummary(profile)).
					Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true))
			})
			navButton(tr("Edit")).Label(trf("Edit SSH profile %s", profile.Name)).
				OnClick(handler(func() { a.openSSHProfileForm(profile.ID) }))
			navButton(tr("Delete")).Label(trf("Delete SSH profile %s", profile.Name)).
				OnClick(handler(func() { a.deleteSSHProfile(profile.ID) }))
		})
	})
}

func (a *app) sshProfilesNow() []sshworkspace.Profile {
	trackUI()
	return slices.Clone(a.settings.SSHProfiles)
}

// sshProfileRowKey remakes a profile's row when what it shows changes.
func sshProfileRowKey(profile sshworkspace.Profile) string {
	return profile.ID + "\x00" + profile.Name + "\x00" + string(profile.AuthMode) + "\x00" + sshProfileSummary(profile)
}

// sshProfileForm is shared by Settings and Home's first-profile flow. Sensitive
// values are write-only drafts: editing never loads an existing secret into a
// visible field, and an empty field keeps the stored value.
func (a *app) sshProfileForm() {
	draft := &a.ssh.profileDraft
	// The modal around it is the card: no second border here.
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string {
				if draft.ID != "" {
					return tr("Edit SSH profile")
				}
				return tr("Add SSH profile")
			})).Style(s.FontWeight(s.Bold), s.FontSize(16), s.Grow(1), s.MinWidth(0))
			iconButton("Close SSH profile form", "Escape", closeIcon, nil, a.closeSSHProfileForm)
		})
		field := func(row, hint, label, placeholder string, value *string) (input *ui.TextInputElement) {
			settingRow(row, hint, func() {
				input = textInput(bind(value)).Placeholder(placeholder)
				input.OnSubmit(handler(a.submitSSHProfileForm))
				recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
			})
			return input
		}
		field("Profile name", "A label for this connection", "SSH profile name", "Production", &draft.Name).Element.AutoFocus()
		field("Host", "DNS name or IP address, without a port", "SSH host", "server.example.com", &draft.Host)
		field("Username", "Remote login name", "SSH username", "git", &draft.Username)
		settingRow("Port", "SSH defaults to 22", func() {
			input := textInput(bind(&draft.Port)).Placeholder("22")
			input.OnSubmit(handler(a.submitSSHProfileForm))
			recordedField(input.Element).Label(tr("SSH port")).Style(s.Width(110))
		})
		settingRow("Authentication", "Agent, private key, or password", a.sshAuthModeSelect)
		ui.DynamicOn(live(func() string { return draft.AuthMode }), func(mode string) {
			switch mode {
			case sshAuthKey:
				field("Private key", "A path on this machine", "SSH private-key path", "~/.ssh/id_ed25519", &draft.PrivateKeyPath)
				field("Key passphrase", "Leave blank to keep the saved passphrase", "SSH private-key passphrase",
					tr("Not stored in settings"), &draft.Passphrase).Password(true)
			case sshAuthPassword:
				field("Password", "Leave blank to keep the saved password", "SSH password",
					tr("Not stored in settings"), &draft.Password).Password(true)
			}
		})
		field("Default remote folder", "Absolute, ~, or ~/folder", "SSH default remote folder", "~/src/project", &draft.DefaultRoot)
		note := func(color s.Color, text func() string) {
			ui.Show(live(func() bool { return text() != "" }), func() {
				ui.Text(live(text)).Style(s.TextColor(color), smallText(1))
			})
		}
		note(s.Palette.Warning, func() string {
			if validSSHRoot(draft.DefaultRoot) {
				return ""
			}
			return tr("Use an absolute POSIX path, ~, or a path beginning with ~/.")
		})
		note(s.Palette.Danger, func() string { return a.ssh.profileFormError })
		// A passed test gets a check mark, so it reads at a glance.
		passed := func() bool { return a.ssh.profileFormNotice == tr("SSH connection succeeded.") }
		note(s.Palette.TextMuted, func() string {
			if passed() {
				return ""
			}
			return a.ssh.profileFormNotice
		})
		ui.Show(live(passed), func() {
			ui.Row().Role(ui.RoleStatus).Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(checkCircleIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Success))
				ui.Text(tr("SSH connection succeeded.")).Style(s.TextColor(s.Palette.Success), smallText(1))
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
			navButton(tr("Test connection")).Disabled(live(func() bool { return a.ssh.profileTestBusy })).
				OnClick(handler(a.testSSHProfile))
			dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH profile form")).OnClick(handler(a.closeSSHProfileForm))
			navPrimaryButton(tr("Save")).Label(tr("Save SSH profile")).OnClick(handler(a.submitSSHProfileForm))
		})
	})
}

// sshAuthModeSelect keeps persisted SSH mode IDs stable while presenting each
// choice in the interface language, just like the language picker does.
func (a *app) sshAuthModeSelect() {
	modes := []string{sshAuthAgent, sshAuthKey, sshAuthPassword}
	names := make([]string, len(modes))
	for index, mode := range modes {
		names[index] = sshAuthModeName(mode)
	}
	chosen := bindFunc(func() string { return sshAuthModeName(a.ssh.profileDraft.AuthMode) }, func(name string) {
		if index := slices.Index(names, name); index >= 0 {
			a.ssh.profileDraft.AuthMode = modes[index]
		}
	})
	recordedInput(selectField(chosen, names)).Label(tr("SSH authentication")).Style(s.Grow(1))
}

func sshAuthModeName(mode string) string {
	switch mode {
	case sshAuthAgent:
		return tr("SSH agent")
	case sshAuthKey:
		return tr("Private key")
	case sshAuthPassword:
		return tr("Password")
	default:
		return mode
	}
}

// sshWorkspaceModal is Home's remote launcher and folder browser.
func (a *app) sshWorkspaceModal() {
	modalOverlay(func() bool { return a.ssh.workspaceOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		// The host-key dialog owns input while a handshake waits. Its separate
		// overlay is outside this panel, even when it overlaps it.
		dismiss := handler(func() {
			if a.ssh.hostKeyPrompt == nil && a.confirm == nil && a.ssh.connectError == "" && !a.ssh.profileFormOpen {
				a.closeSSHWorkspacePicker()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			const title = "Open remote workspace"
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(760), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			// The profile list needs room to be useful, so it opens tall. Once a
			// profile is chosen the folder browser has a height of its own, and a
			// tall panel would only leave an empty band under the buttons.
			panel.Style(s.MinHeight(func() s.Length {
				trackUI()
				if _, chosen := a.selectedSSHProfile(); chosen {
					return s.Px(0)
				}
				// One height for both tabs, so switching does not move them.
				return s.Px(500)
			}))
			pressOnBackdrop(back, panel, dismiss)
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Show(live(func() bool { _, ok := a.selectedSSHProfile(); return ok }), func() {
						ui.DynamicOn(live(func() bool { return a.ssh.containers.open }), func(containers bool) {
							hint := "Choose another profile"
							if containers {
								hint = "Choose another container"
							}
							iconButton("Back", hint, backIcon, nil, a.chooseAnotherSSHProfile)
						})
					})
					ui.Box().Style(s.Width(36), s.Height(36), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.DynamicOn(live(func() bool { return a.ssh.containers.open }), func(containers bool) {
							icon := remotesIcon
							if containers {
								icon = containerIcon
							}
							ui.Icon(icon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
						})
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						// Once one is chosen, the heading is its name.
						ui.Text(live(func() string {
							if selected, ok := a.selectedSSHProfile(); ok {
								return selected.Name
							}
							return tr(title)
						})).Style(s.FontSize(19), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
						ui.Text(live(func() string {
							if selected, ok := a.selectedSSHProfile(); ok {
								return sshProfileSummary(selected)
							}
							if a.ssh.containers.open {
								return tr("Choose a running container and a Git folder in it")
							}
							return tr("Choose a profile and a remote Git folder")
						})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
					})
					iconButton("Close SSH workspace", "Escape", closeIcon, nil, a.closeSSHWorkspacePicker)
				})
				// Which way in, until one is taken.
				ui.Show(live(func() bool { _, chosen := a.selectedSSHProfile(); return !chosen }), a.remoteTabs, nil)
				// The empty state sits outside the scroll view, so that it can
				// take the room under the header and center itself in it.
				// The containers too: what stands for an empty list is centered in
				// the room, and a long list scrolls by itself.
				ui.Show(live(func() bool {
					_, chosen := a.selectedSSHProfile()
					return a.ssh.containers.open && !chosen
				}), a.containerStep, func() {
					ui.Show(live(func() bool { return len(a.settings.SSHProfiles) == 0 && !a.ssh.containers.open }), a.sshWorkspaceEmptyState, func() {
						ui.Show(live(func() bool { _, ok := a.selectedSSHProfile(); return ok }), func() {
							ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(2), s.NoShrink(true)).Children(a.sshWorkspaceFolderStep)
							})
						}, a.sshWorkspaceProfileStep)
					})
				})
			})
		})
	})
}

// sshWorkspaceProfileStep is the first step: the profiles, and nothing else.
// Choosing one moves on to its folders.
func (a *app) sshWorkspaceProfileStep() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(10)).Children(a.sshWorkspaceProfileList)
}

func (a *app) sshWorkspaceProfileList() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		input := searchField(bind(&a.ssh.profileQuery)).Placeholder(tr("Search SSH profiles"))
		input.Label(tr("Search SSH profiles")).Style(s.Grow(1), s.MinWidth(0))
		iconTextButton("New SSH profile", "Create a profile without leaving Home", plusIcon, false, func() {
			a.openSSHProfileForm("")
		})
	})
	matching := func() []sshworkspace.Profile {
		query := strings.ToLower(strings.TrimSpace(a.ssh.profileQuery))
		var found []sshworkspace.Profile
		for _, profile := range a.sshProfilesNow() {
			if strings.Contains(strings.ToLower(profile.Name+"\n"+sshProfileSummary(profile)), query) {
				found = append(found, profile)
			}
		}
		return found
	}
	ui.DynamicOn(live(func() bool { return len(matching()) == 0 }), func(none bool) {
		if none {
			containerNotice(remotesIcon, s.Palette.TextMuted, tr("No matching profiles"), "")
			return
		}
		framedList(matching, sshProfileRowKey, containerRowHeight, tr("SSH profiles"), a.sshWorkspaceChooserRow)
	})
}

// chooseAnotherSSHProfile goes back from a profile's folders to the list.
func (a *app) chooseAnotherSSHProfile() {
	a.cancelSSHWorkspaceResolve()
	a.ssh.workspaceProfileID = ""
	a.ssh.workspaceRoot = defaultSSHFolder
	a.ssh.browser = sshBrowserState{}
	a.ssh.workspaceError = ""
}

// sshWorkspaceEmptyState is the picker with no profile yet: one call to action,
// in the middle of the dialog rather than a line of text and a corner button.
func (a *app) sshWorkspaceEmptyState() {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(300), s.Grow(1), s.Gap(10), s.Padding(24),
		s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(56), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.14)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 6)) })).Children(func() {
			ui.Icon(remotesIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
		})
		ui.Text(tr("No SSH profiles yet")).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(tr("Add a host to open a Git folder on it from Home.")).
			Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		navPrimaryButton(tr("New SSH profile")).Label(tr("New SSH profile")).
			OnClick(handler(func() { a.openSSHProfileForm("") })).Style(s.Margin(8, 0, 0, 0))
	})
}

// sshWorkspaceFolderStep is the second step: the folders of the chosen profile,
// under the dialog's heading that names it. One bar says where this is and
// narrows the list; the buttons share their line with what the folder is.
func (a *app) sshWorkspaceFolderStep() {
	browse := func() { a.loadSSHFolder(a.ssh.workspaceRoot, false, false) }
	ui.Row().Label(tr("Remote folder")).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		input := textInput(bind(&a.ssh.workspaceRoot)).Placeholder("/home/user/project").
			OnChange(handler(a.editSSHFolderPath)).OnSubmit(handler(browse))
		recordedField(input.Element).Label(tr("SSH workspace remote folder")).Style(s.Grow(1), s.MinWidth(0))
		filter := searchField(bind(&a.ssh.browser.Filter)).Placeholder(tr("Filter"))
		filter.Label(tr("Filter folder contents")).Style(s.Width(180), s.NoShrink(true))
		flatIconButton("Browse remote folder", "Browse remote folder", refreshIcon, 15, 6,
			func() bool { return a.ssh.workspaceResolving }, browse)
	})
	a.sshFolderBrowser()
	ui.Show(live(func() bool { return a.ssh.workspaceError != "" }), func() {
		ui.Text(live(func() string { return a.ssh.workspaceError })).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(a.sshFolderStatus)
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH workspace")).OnClick(handler(a.closeSSHWorkspacePicker))
		navPrimaryButton(tr("Open")).Label(tr("Open selected SSH workspace")).
			Disabled(live(func() bool {
				return a.ssh.workspaceResolving || a.ssh.workspaceProfileID == "" || a.ssh.browser.Listing.Untrusted != ""
			})).
			OnClick(handler(a.openSelectedSSHWorkspace))
	})
}

// sshFolderStatus says what opening the listed folder gives.
func (a *app) sshFolderStatus() {
	listed := func() bool { return !a.ssh.workspaceResolving && a.ssh.browser.Listing.Root != "" }
	ui.Show(live(func() bool { return listed() && a.ssh.browser.Listing.Repository }), func() {
		ui.Icon(checkCircleIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success), s.NoShrink(true))
		ui.Text(tr("This folder is managed by Git")).Style(s.SingleLine(true))
	}, nil)
	ui.Show(live(func() bool { return listed() && a.ssh.browser.Listing.Untrusted != "" }), func() {
		ui.Icon(warningIcon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.Warning))
		ui.Text(tr("Git does not trust this folder")).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		navButton(tr("Trust folder")).Label(tr("Trust folder")).OnClick(handler(a.askTrustSSHFolder)).Style(s.NoShrink(true))
	}, nil)
	ui.Show(live(func() bool {
		return listed() && !a.ssh.browser.Listing.Repository && a.ssh.browser.Listing.Untrusted == ""
	}), func() {
		// Not a fault: a folder without Git opens too, in the Editor alone.
		ui.Icon(fileCodeIcon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Open in Editor mode")).Style(s.SingleLine(true))
			// The list marks the repositories it has; say so when it has one.
			ui.Text(live(func() string {
				if a.ssh.browser.Listing.NoGit {
					return tr("Git is not installed there.")
				}
				if len(a.ssh.browser.Listing.Repositories) > 0 {
					return tr("For Git features, choose a folder marked Git.")
				}
				return tr("For Git features, choose a folder that contains .git.")
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"))
		})
	}, nil)
}

func (a *app) sshFolderBrowser() {
	type shape struct {
		busy, repository bool
		root, entries    string
	}
	ui.DynamicOn(live(func() shape {
		listing := a.ssh.browser.Listing
		var entries strings.Builder
		for _, entry := range listing.Entries {
			fmt.Fprintf(&entries, "%s %o\n", entry.Name(), entry.Mode())
		}
		return shape{a.ssh.workspaceResolving, listing.Repository, listing.Root, entries.String()}
	}), func(now shape) { a.sshFolderContents(now.busy) })
}

// sshBrowserEntry is one line of the remote folder: its parent, a folder to
// walk into, or a file that is only shown.
type sshBrowserEntry struct {
	name, label, target string
	// parent is the ".." line, which can be opened but never deleted.
	parent bool
}

func (a *app) sshFolderContents(busy bool) {
	listing := a.ssh.browser.Listing
	var entries []sshBrowserEntry
	if listing.Root != "" && listing.Root != "/" {
		entries = append(entries, sshBrowserEntry{"..", tr("Parent folder"), path.Dir(listing.Root), true})
	}
	for _, entry := range listing.Entries {
		line := sshBrowserEntry{name: entry.Name(), label: entry.Name()}
		if entry.IsDir() || entry.Mode()&os.ModeSymlink != 0 {
			line.label = trf("Browse remote folder %s", entry.Name())
			line.target = path.Join(listing.Root, entry.Name())
		}
		entries = append(entries, line)
	}
	windowSize := ui.Current().Size()
	height := s.Dynamic(func() s.Attr {
		// Give the list half the extra height above a compact 720px window.
		height := windowSize.Get().Height
		return s.Height(max(180, min(480, height-400, 320+max(0, height-720)/2)))
	})
	frame := s.Of(height, s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
	var browser ui.Element
	if !busy && listing.Root != "" && len(listing.Entries) > 0 {
		// Only visible directory entries are built. Large remote folders must
		// not turn hover and unrelated updates into thousands of new widgets.
		// What the filter leaves; the way up always stays.
		shown := func() []sshBrowserEntry {
			filter := strings.ToLower(strings.TrimSpace(a.ssh.browser.Filter))
			if filter == "" {
				return entries
			}
			var found []sshBrowserEntry
			for _, entry := range entries {
				if entry.parent || strings.Contains(strings.ToLower(entry.name), filter) {
					found = append(found, entry)
				}
			}
			return found
		}
		list := appList(&a.ssh.browser.List, shown,
			func(entry sshBrowserEntry) string { return entry.name },
			func(entry sshBrowserEntry, _ ui.ListRow) {
				if entry.target != "" {
					a.sshBrowserFolderRow(entry, busy)
					return
				}
				a.sshBrowserFileRow(entry)
			})
		browser = list.Element
		browser.Style(s.Padding(6))
	} else if busy || listing.Root == "" {
		browser = ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8))
		browser.Children(func() {
			if busy {
				ui.Spinner().Label(tr("Loading remote folder…"))
				ui.Text(tr("Loading remote folder…")).Style(s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(tr("No folder loaded")).Style(s.TextColor(s.Palette.TextMuted))
			}
		})
	} else {
		browser = ui.ScrollView()
		browser.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(6)).Children(func() {
				for _, entry := range entries {
					a.sshBrowserFolderRow(entry, busy)
				}
				ui.Text(tr("This folder is empty")).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	}
	browser.Label(tr("Remote folder contents")).Style(frame).PopoverMenu(safeEvent(a.sshBrowserContextMenu))
	if busy || listing.Root == "" {
		return
	}
	a.sshBrowserCreateForm()
}

// sshBrowserRowLook highlights the entry whose right-click menu is open, so the
// menu and the highlight never name different entries.
func (a *app) sshBrowserRowLook(name string) s.Attr {
	window := ui.Current()
	return s.Dynamic(func() s.Attr {
		trackUI()
		// Read first, always: only a value read here makes this row repaint
		// when a menu opens or closes.
		menuOpen := window.PopoverMenuOpen()
		if menuOpen && a.ssh.browser.MenuTarget == name {
			return s.Background(s.Palette.Accent.Alpha(0.16))
		}
		return s.Hover(s.Background(s.Palette.SurfaceHover))
	})
}

// sshBrowserRowMenu attaches the entry's own menu to its row. A right-click
// chooses the entry before the menu opens.
func (a *app) sshBrowserRowMenu(row ui.Element, entry sshBrowserEntry) {
	row.ObserveInput(a.rightClickChooses(func() { a.ssh.browser.MenuTarget = entry.name })).
		PopoverMenu(safeEvent(func(m *ui.Menu) { a.sshBrowserEntryMenu(m, entry) }))
}

const sshBrowserRowHeight = 34

func (a *app) sshBrowserFolderRow(entry sshBrowserEntry, busy bool) {
	repo := !entry.parent && a.ssh.browser.Listing.Repositories[entry.name]
	button := navButtonBase().Label(entry.label).Disabled(busy).
		OnClick(handler(func() { a.loadSSHFolder(entry.target, false, false) }))
	button.Style(s.Width(s.Fill), s.Height(sshBrowserRowHeight), s.Padding(0, 10), s.Gap(10), s.Align(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), a.sshBrowserRowLook(entry.name))
	a.sshBrowserRowMenu(button, entry)
	button.Children(func() {
		icon, color := folderIcon, s.Palette.TextMuted
		switch {
		case entry.parent:
			icon = arrowUpIcon
		case repo:
			icon, color = branchIcon, s.Palette.Accent
		}
		ui.Icon(icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(color))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			name := ui.Text(entry.name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			if repo {
				name.Style(s.FontWeight(s.Semibold))
				ui.Text("Git").Style(s.NoShrink(true), s.FontSize(11), s.TextColor(s.Palette.Accent), s.Padding(0, 7),
					s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(999))
			}
		})
		ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.6)))
	})
}

// sshBrowserFileRow is a file: shown, never opened, but it has a menu.
func (a *app) sshBrowserFileRow(entry sshBrowserEntry) {
	row := ui.Row().Label(entry.label).Style(s.Width(s.Fill), s.Height(sshBrowserRowHeight), s.Padding(0, 10), s.Gap(10),
		s.Align(s.Center), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), a.sshBrowserRowLook(entry.name))
	a.sshBrowserRowMenu(row, entry)
	row.Children(func() {
		ui.Icon(fileIcon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
		ui.Text(entry.name).Tooltip(entry.name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
	})
}

// sshBrowserContextMenu is the menu of the empty part of the list.
func (a *app) sshBrowserContextMenu(m *ui.Menu) {
	a.sshBrowserCreateItems(m)
}

func (a *app) sshBrowserCreateItems(m *ui.Menu) {
	disabled := a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" || a.ssh.workspaceRoot != a.ssh.browser.Listing.Root
	m.Item(tr("New Folder")).Disabled(disabled).OnClick(handler(func() {
		a.beginSSHBrowserCreate(true)
	}))
	m.Item(tr("New File")).Disabled(disabled).OnClick(handler(func() {
		a.beginSSHBrowserCreate(false)
	}))
}

// sshBrowserEntryMenu is the menu of one entry: open it, create beside it, and
// delete it after a confirmation.
func (a *app) sshBrowserEntryMenu(m *ui.Menu, entry sshBrowserEntry) {
	if entry.target != "" {
		m.Item(tr("Open")).Disabled(a.ssh.workspaceResolving).OnClick(handler(func() {
			a.loadSSHFolder(entry.target, false, false)
		}))
		m.Separator()
	}
	a.sshBrowserCreateItems(m)
	if entry.parent {
		return
	}
	m.Separator()
	m.Item(tr("Delete")).Disabled(a.ssh.workspaceResolving).OnClick(handler(func() {
		a.askDeleteSSHBrowserEntry(entry)
	}))
}

func (a *app) sshBrowserCreateForm() {
	ui.Show(live(func() bool { return a.ssh.browser.CreateOpen }), func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(live(func() string {
				if a.ssh.browser.CreateDirectory {
					return tr("New Folder")
				}
				return tr("New File")
			})).Style(s.FontWeight(s.Bold))
			root := live(func() string { return a.ssh.browser.CreateRoot })
			ui.Text(root).Tooltip(root).Style(s.SingleLine(true))
			input := textInput(bind(&a.ssh.browser.CreateName)).OnSubmit(handler(a.submitSSHBrowserCreate))
			recordedField(input.Element).Label(tr("Name")).AutoFocus()
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel creating remote entry")).
					OnClick(handler(func() { a.ssh.browser.CreateOpen = false }))
				navPrimaryButton(tr("Create")).Label(tr("Create remote entry")).OnClick(handler(a.submitSSHBrowserCreate))
			})
		})
	})
}

// sshWorkspaceChooserRow is one profile: what opens it, and what changes it.
func (a *app) sshWorkspaceChooserRow(profile sshworkspace.Profile) ui.Element {
	services := currentServices()
	selected := func() bool { trackUI(); return profile.ID == a.ssh.workspaceProfileID }
	choose := func() { a.selectSSHWorkspaceProfile(profile.ID) }
	edit := func() { a.openSSHProfileForm(profile.ID) }
	remove := func() {
		a.askConfirm(confirmRequest{
			title:        "Delete SSH profile",
			message:      trf("Delete SSH profile %s?", profile.Name),
			detail:       "Its saved password or passphrase is removed too.",
			confirmLabel: "Delete",
			destructive:  true,
			run:          func() { a.deleteSSHProfile(profile.ID) },
		})
	}
	row := ui.Row()
	row.Style(s.Width(s.Fill), s.Height(containerRowHeight), s.Align(s.Center), s.Gap(4), s.Padding(0, 8, 0, 0))
	row.Children(func() {
		open := navButtonBase().Role(ui.RoleRadio).Checked(selected).Label(trf("Use SSH profile %s", profile.Name)).
			OnClick(handler(choose))
		plain := s.Of(s.Background(s.RGBA(0, 0, 0, 0)), s.TextColor(s.Palette.Text))
		open.Style(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Height(containerRowHeight), s.Align(s.Center),
			s.Padding(0, 10), s.Gap(12), s.BorderWidth(0), plain, s.Hover(plain), s.Checked(plain))
		open.Children(func() {
			ui.Box().Style(s.Width(34), s.Height(34), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(8)).Children(func() {
				ui.Icon(remotesIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(profile.Name).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					pickerBadge(sshAuthModeName(string(profile.AuthMode)))
				})
				ui.Text(sshProfileSummary(profile)).Style(s.TextColor(s.Palette.TextMuted), smallText(2),
					s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			})
		})
		sshRowAction(trf("Edit SSH profile %s", profile.Name), "Edit this profile", editIcon, edit)
		sshRowAction(trf("Delete SSH profile %s", profile.Name), "Delete this profile", trashIcon, remove)
	})
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		m.Item(tr("Open")).OnClick(handler(choose))
		m.Item(tr("Edit")).OnClick(handler(edit))
		m.Separator()
		m.Item(tr("Copy host")).OnClick(handler(func() { a.notifyCopied(services, "host", profile.Host) }))
		m.Item(tr("Copy SSH command")).OnClick(handler(func() { a.notifyCopied(services, "SSH command", sshCommand(profile)) }))
		m.Separator()
		m.Item(tr("Delete")).OnClick(handler(remove))
	}))
	return row
}

// sshCommand is what reaches the profile's host from a terminal.
func sshCommand(profile sshworkspace.Profile) string {
	command := "ssh "
	if profile.Port != 0 && profile.Port != sshworkspace.DefaultPort {
		command += fmt.Sprintf("-p %d ", profile.Port)
	}
	return command + profile.Username + "@" + profile.Host
}

// pickerBadge is the small label beside a picker row's name.
func pickerBadge(text string) {
	ui.Text(text).Style(s.NoShrink(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted),
		s.Padding(1, 7), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(999))
}

// sshProfileFormModal is the second dialog, over the picker: adding or editing
// a profile never replaces the list the user came from. Settings opens it the
// same way, over itself.
func (a *app) sshProfileFormModal() {
	modalOverlay(func() bool { return (a.ssh.workspaceOpen || a.settingsUI.open) && a.ssh.profileFormOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := handler(func() {
			if a.ssh.hostKeyPrompt == nil && a.confirm == nil {
				a.closeSSHProfileForm()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("SSH profiles"))
			panel.Style(s.Width(600), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(92)), s.Padding(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			pressOnBackdrop(back, panel, dismiss)
			panel.Children(func() {
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(2), s.NoShrink(true)).Children(a.sshProfileForm)
				})
			})
		})
	})
}

// sshRowAction is a profile row's action: quiet, and always in its place.
func sshRowAction(label, tooltip string, icon *ui.SVG, run func()) {
	button := navButtonBase().Label(label).Tooltip(tr(tooltip)).OnClick(handler(run))
	button.Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
		cornerRadius(6), s.Hover(s.Background(s.Palette.Border)))
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted)) })
}
