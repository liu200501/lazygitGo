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
		ui.Show(live(func() bool { return a.ssh.profileFormOpen }), a.sshProfileForm, a.sshProfileList)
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
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 5) })).Children(func() {
			ui.Icon(remotesIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
			ui.Text(tr("No SSH profiles yet")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Add a host to open a Git folder on it from Home.")).
				Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
	})
	ui.For(a.sshProfilesNow, sshProfileRowKey, func(profile sshworkspace.Profile) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(11, 12), s.NoShrink(true),
			s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 3) })).Children(func() {
			ui.Box().Style(s.Width(34), s.Height(34), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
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
	return profile.ID + "\x00" + profile.Name + "\x00" + sshProfileSummary(profile)
}

// sshProfileForm is shared by Settings and Home's first-profile flow. Sensitive
// values are write-only drafts: editing never loads an existing secret into a
// visible field, and an empty field keeps the stored value.
func (a *app) sshProfileForm() {
	draft := &a.ssh.profileDraft
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14), s.NoShrink(true), s.Background(s.Palette.Surface.Alpha(0.55)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 5) })).Children(func() {
		ui.Text(live(func() string {
			if draft.ID != "" {
				return tr("Edit SSH profile")
			}
			return tr("Add SSH profile")
		})).Style(s.FontWeight(s.Bold), s.FontSize(16))
		field := func(row, hint, label, placeholder string, value *string) (input *ui.TextInputElement) {
			settingRow(row, hint, func() {
				input = ui.TextInput(bind(value)).Placeholder(placeholder)
				input.OnSubmit(handler(a.submitSSHProfileForm))
				recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
			})
			return input
		}
		field("Profile name", "A label for this connection", "SSH profile name", "Production", &draft.Name).Element.AutoFocus()
		field("Host", "DNS name or IP address, without a port", "SSH host", "server.example.com", &draft.Host)
		field("Username", "Remote login name", "SSH username", "git", &draft.Username)
		settingRow("Port", "SSH defaults to 22", func() {
			input := ui.TextInput(bind(&draft.Port)).Placeholder("22")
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
		note(s.Palette.TextMuted, func() string { return a.ssh.profileFormNotice })
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
			navButton(tr("Test connection")).Disabled(live(func() bool { return a.ssh.profileTestBusy })).
				OnClick(handler(a.testSSHProfile))
			dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH profile form")).OnClick(handler(a.closeSSHProfileForm))
			navPrimaryButton(tr("Save SSH profile")).OnClick(handler(a.submitSSHProfileForm))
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
	recordedInput(ui.Select(chosen, names)).Label(tr("SSH authentication")).Style(s.Grow(1))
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
			if a.ssh.hostKeyPrompt == nil && a.confirm == nil {
				a.closeSSHWorkspacePicker()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Open SSH workspace"))
			panel.Style(s.Width(760), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 8) }))
			pressOnBackdrop(back, panel, dismiss)
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(36), s.Height(36), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(remotesIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Open SSH workspace")).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr("Choose a profile and a remote Git folder")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close SSH workspace", "Escape", closeIcon, nil, a.closeSSHWorkspacePicker)
				})
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(2), s.NoShrink(true)).Children(func() {
						ui.Show(live(func() bool { return a.ssh.profileFormOpen }), a.sshProfileForm, a.sshWorkspaceProfiles)
					})
				})
			})
		})
	})
}

func (a *app) sshWorkspaceProfiles() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(tr("SSH profiles")).Style(s.FontWeight(s.Bold), s.Grow(1))
		iconTextButton("New SSH profile", "Create a profile without leaving Home", plusIcon, false, func() {
			a.openSSHProfileForm("")
		})
	})
	ui.Show(live(func() bool { return len(a.settings.SSHProfiles) == 0 }), func() {
		ui.Text(tr("No SSH profiles yet. Create one to continue.")).Style(s.TextColor(s.Palette.TextMuted))
	}, a.sshWorkspaceChooser)
}

func (a *app) sshWorkspaceChooser() {
	ui.For(a.sshProfilesNow, sshProfileRowKey, func(profile sshworkspace.Profile) {
		selected := func() bool { trackUI(); return profile.ID == a.ssh.workspaceProfileID }
		button := navButtonBase().Role(ui.RoleRadio).Checked(selected).Label(trf("Use SSH profile %s", profile.Name)).
			OnClick(handler(func() { a.selectSSHWorkspaceProfile(profile.ID) }))
		button.Style(s.Width(s.Fill), s.Padding(11, 12), s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.BorderWidth(1),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 3) }), s.Dynamic(func() s.Attr {
				if selected() {
					look := s.Of(s.Background(s.Palette.Accent.Alpha(0.13)), s.BorderColor(s.Palette.Accent.Alpha(0.55)))
					return s.Of(look, s.Checked(look, s.TextColor(s.Palette.Text)))
				}
				return s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border),
					s.Hover(s.Background(s.Palette.SurfaceHover)))
			}))
		button.Children(func() {
			ui.Icon(remotesIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(profile.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(sshProfileSummary(profile)).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true))
			})
			ui.Show(selected, func() { ui.Icon(commitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent)) })
		})
	})
	ui.Divider()
	browse := func() { a.loadSSHFolder(a.ssh.workspaceRoot, false, false) }
	ui.Column().Style(s.Gap(5)).Children(func() {
		ui.Text(tr("Remote folder")).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			input := ui.TextInput(bind(&a.ssh.workspaceRoot)).Placeholder("/home/user/project").
				OnChange(handler(a.editSSHFolderPath)).OnSubmit(handler(browse))
			recordedField(input.Element).Label(tr("SSH workspace remote folder")).Style(s.Grow(1))
			flatIconButton("Browse remote folder", "Browse remote folder", folderOpenIcon, 16, 6,
				func() bool { return a.ssh.workspaceResolving }, browse)
		})
		ui.Text(tr("Use an absolute POSIX path, ~, or a path beginning with ~/.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
	a.sshFolderBrowser()
	ui.Show(live(func() bool { return a.ssh.workspaceError != "" }), func() {
		ui.Text(live(func() string { return a.ssh.workspaceError })).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
	ui.Text(live(func() string {
		if selected, ok := a.selectedSSHProfile(); ok {
			return fmt.Sprintf("%s · %s", selected.Name, sshAuthModeName(string(selected.AuthMode)))
		}
		return ""
	})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH workspace")).OnClick(handler(a.closeSSHWorkspacePicker))
		navPrimaryButton(tr("Open")).Label(tr("Open selected SSH workspace")).
			Disabled(live(func() bool { return a.ssh.workspaceResolving || a.ssh.workspaceProfileID == "" })).
			OnClick(handler(a.openSelectedSSHWorkspace))
	})
}

func (a *app) sshFolderBrowser() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		recordedInput(ui.Switch(bind(&a.ssh.browser.AllowInit), "")).Label(tr("Allow creating a Git repository")).
			Disabled(live(func() bool { return a.ssh.workspaceResolving }))
		ui.Text(tr("Allow creating a Git repository"))
	})
	ui.Show(live(func() bool { return a.ssh.browser.AllowInit }), func() {
		ui.Text(tr("Open creates a Git repository here if needed.")).Style(s.TextColor(s.Palette.TextMuted))
	})
	root := live(func() string { return a.ssh.workspaceRoot })
	ui.Text(root).Tooltip(root).Style(s.SingleLine(true), s.FontWeight(s.Bold))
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
}

func (a *app) sshFolderContents(busy bool) {
	listing := a.ssh.browser.Listing
	var entries []sshBrowserEntry
	if listing.Root != "" && listing.Root != "/" {
		entries = append(entries, sshBrowserEntry{"..", tr("Parent folder"), path.Dir(listing.Root)})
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
		return s.Height(min(480, 180+max(0, windowSize.Get().Height-720)/2))
	})
	frame := s.Of(height, s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	var browser ui.Element
	if !busy && listing.Root != "" && len(listing.Entries) > 0 {
		// Only visible directory entries are built. Large remote folders must
		// not turn hover and unrelated updates into thousands of new widgets.
		list := appList(&a.ssh.browser.List, func() []sshBrowserEntry { return entries },
			func(entry sshBrowserEntry) string { return entry.name },
			func(entry sshBrowserEntry, _ ui.ListRow) {
				if entry.target != "" {
					a.sshBrowserFolderRow(entry.name, entry.label, entry.target, busy)
					return
				}
				ui.Text(entry.name).Tooltip(entry.name).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Padding(6, 8))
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
					a.sshBrowserFolderRow(entry.name, entry.label, entry.target, busy)
				}
				ui.Text(tr("This folder is empty")).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	}
	browser.Label(tr("Remote folder contents")).Style(frame).PopoverMenu(a.sshBrowserContextMenu)
	if busy || listing.Root == "" {
		return
	}
	a.sshBrowserCreateForm()
	if listing.Repository {
		ui.Text(tr("This folder is managed by Git")).Style(s.TextColor(s.Palette.Accent))
	} else {
		ui.Text(tr("This folder is not a Git repository")).Style(s.TextColor(s.Palette.Warning))
	}
}

func (a *app) sshBrowserFolderRow(name, label, target string, busy bool) {
	button := navButtonBase().Label(label).Tooltip(target).Disabled(busy).
		OnClick(handler(func() { a.loadSSHFolder(target, false, false) }))
	button.Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(8), s.Align(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.Children(func() {
		ui.Icon(folderOpenIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
		ui.Text(name).Style(s.SingleLine(true), s.Grow(1))
	})
}

func (a *app) sshBrowserContextMenu(m *ui.Menu) {
	disabled := a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" || a.ssh.workspaceRoot != a.ssh.browser.Listing.Root
	m.Item(tr("New Folder")).Disabled(disabled).OnClick(handler(func() {
		a.beginSSHBrowserCreate(true)
	}))
	m.Item(tr("New File")).Disabled(disabled).OnClick(handler(func() {
		a.beginSSHBrowserCreate(false)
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
			input := ui.TextInput(bind(&a.ssh.browser.CreateName)).OnSubmit(handler(a.submitSSHBrowserCreate))
			recordedField(input.Element).Label(tr("Name")).AutoFocus()
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel creating remote entry")).
					OnClick(handler(func() { a.ssh.browser.CreateOpen = false }))
				navPrimaryButton(tr("Create")).Label(tr("Create remote entry")).OnClick(handler(a.submitSSHBrowserCreate))
			})
		})
	})
}
