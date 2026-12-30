package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

var identityIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="5" width="20" height="14" rx="2"/><circle cx="8.5" cy="11" r="2"/><path d="M5.5 16a3.2 3.2 0 0 1 6 0M15 10h4M15 14h4"/></svg>`))

// identitySettings is the Settings page of the identities.
func (a *app) identitySettings() {
	// Built once as the page shows, so it reads what other programs wrote since.
	a.refreshGitIdentities()
	a.scanRepositoryAuthors()
	settingsSection(func() {
		settingsGroup(identityIcon, "Git identities", "Who your commits are from, by folder or by server", func() {
			iconTextButton("Git setup", "Git, hosting, identity and SSH keys", gitIcon, false, func() { a.openGitReady(gitReadyGit) })
			iconTextButton("Add identity", "Add a name and email, and where to use them", plusIcon, false, func() {
				name := ""
				if len(a.identity.set.Identities) > 0 {
					name = a.identity.set.Identities[0].Name
				}
				a.openIdentityForm(gitidentity.Identity{Name: name})
			})
		})
		settingsNote(tr("These are saved in your own Git configuration, so the terminal and other tools follow them too."), 1)
		ui.Show(live(func() bool { return a.identity.err != "" }), func() {
			ui.Text(live(func() string { return a.identity.err })).Style(s.TextColor(s.Palette.Danger), smallText(1))
		})
		ui.For(func() []gitidentity.Identity { trackUI(); return slices.Clone(a.identity.set.Identities) }, identityRowKey, a.identityRow)
		a.identitySuggestions()
		a.identityLookup()
	})
}

func identityRowKey(identity gitidentity.Identity) string {
	parts := []string{identity.File, identity.Label, identity.Name, identity.Email, identity.SigningKey, identity.SSHKey}
	for _, rule := range identity.Rules {
		parts = append(parts, rule.Value)
	}
	return strings.Join(parts, "\x00")
}

func identityAuthor(identity gitidentity.Identity) string {
	if identity.Name == "" && identity.Email == "" {
		return tr("Not set")
	}
	return authorIdentity(repository.Commit{AuthorName: identity.Name, AuthorEmail: identity.Email})
}

func (a *app) identityRow(identity gitidentity.Identity) {
	label := identityLabel(identity)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(11, 12), s.NoShrink(true), settingsCard(0.55, 3)).Children(func() {
		settingsBadge(identityIcon, 34, 17, 2, 0.12)
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(label).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(identityAuthor(identity)).Tooltip(identityAuthor(identity)).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
			if identity.Default {
				settingsNote(tr("Used where no rule matches"), 2)
				return
			}
			if len(identity.Rules) == 0 {
				settingsNote(tr("No rule yet: choose it in a repository"), 2)
				return
			}
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, rule := range identity.Rules {
					identityRuleBadge(rule)
				}
			})
		})
		navButton(tr("Edit")).Label(trf("Edit identity %s", label)).OnClick(handler(func() { a.openIdentityForm(identity) }))
		if !identity.Default {
			navButton(tr("Delete")).Label(trf("Delete identity %s", label)).OnClick(handler(func() { a.deleteIdentity(identity) }))
		}
	})
}

func identityRuleBadge(rule gitidentity.Rule) {
	icon, color := remotesIcon, s.Palette.Accent
	if rule.Kind == gitidentity.Folder {
		icon = folderIcon
	}
	badgePill(icon, rule.Value, identityRuleTooltip(rule), color)
}

func identityRuleTooltip(rule gitidentity.Rule) string {
	switch rule.Kind {
	case gitidentity.Folder:
		return trf("Every repository under %s", rule.Value)
	case gitidentity.Remote:
		return trf("Every repository with a remote on %s", rule.Value)
	}
	return rule.Value
}

// identityFormModal adds or edits an identity, over Settings.
func (a *app) identityFormModal() {
	covered := func() bool { return a.confirm != nil }
	a.repositoryFormModalUnder(&a.identity.formOpen, covered, 620, "Git identity", "", identityIcon, a.identityForm, nil, nil)
}

func (a *app) identityForm() {
	state := &a.identity
	field := func(row, hint, label, placeholder string, value *string) *ui.TextInputElement {
		var input *ui.TextInputElement
		settingRow(row, hint, func() {
			input = textInput(bind(value)).Placeholder(placeholder)
			input.OnSubmit(handler(a.saveIdentity))
			recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
		})
		return input
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		if !state.draft.Default {
			field("Identity name", "What you call it", "Identity name", tr("Work"), &state.draft.Label).Element.AutoFocus()
		}
		field("Git name", "Shown as the author", "Identity Git name", "Ada Lovelace", &state.draft.Name)
		field("Git email", "The address your account there knows", "Identity Git email", "ada@example.com", &state.draft.Email)
		field("Signing key", "Optional", "Identity signing key", "~/.ssh/id_ed25519.pub", &state.draft.SigningKey)
		if !state.draft.Default {
			field("SSH key", "The private key for these repositories, for a second account on one server. Leave it empty to let ssh choose.", "Identity SSH key", "~/.ssh/id_work", &state.draft.SSHKey)
			a.identityRulesForm()
		}
		ui.Show(live(func() bool { return state.formError != "" }), func() {
			ui.Text(live(func() string { return state.formError })).Style(s.TextColor(s.Palette.Danger), smallText(1))
		})
	})
	ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel identity form")).OnClick(handler(a.closeIdentityForm))
		navPrimaryButton(tr("Save")).Disabled(live(func() bool { return state.busy })).OnClick(handler(a.saveIdentity))
	})
}

func (a *app) identityRulesForm() {
	state := &a.identity
	settingRow("Use it for", "Git picks it by itself there", func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			ui.For(func() []gitidentity.Rule { trackUI(); return slices.Clone(state.draft.Rules) },
				func(rule gitidentity.Rule) string { return rule.Value }, func(rule gitidentity.Rule) {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						identityRuleBadge(rule)
						ui.Spacer()
						flatIconButton(trf("Remove rule %s", rule.Value), tr("Remove this rule"), closeIcon, 13, 4,
							func() bool { return false }, func() { a.removeDraftRule(rule) })
					})
				})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				for _, choice := range []struct {
					kind  gitidentity.RuleKind
					label string
				}{{gitidentity.Folder, "Folder"}, {gitidentity.Remote, "Server"}} {
					settingsOptionButton(tr(choice.label), func() bool { trackUI(); return state.ruleKind == choice.kind }).
						OnClick(handler(func() { state.ruleKind = choice.kind }))
				}
				ui.DynamicOn(live(func() gitidentity.RuleKind { return state.ruleKind }), func(kind gitidentity.RuleKind) {
					placeholder := "gitlab.com, gitlab.com/team"
					if kind == gitidentity.Folder {
						placeholder = "~/work"
					}
					input := textInput(bind(&state.ruleText)).Placeholder(placeholder)
					input.OnSubmit(handler(func() { a.addTypedRule() }))
					recordedField(input.Element).Label(tr("New rule")).Style(s.Grow(1), s.MinWidth(80))
					if kind == gitidentity.Folder {
						iconButton("Choose folder", "Choose a folder for this identity", folderIcon, nil, a.chooseIdentityFolder)
					}
				})
				navButton(tr("Add")).Label(tr("Add rule")).Style(s.Height(settingsControlHeight)).OnClick(handler(func() { a.addTypedRule() }))
			})
		})
	})
}

// identityModal says who this repository commits as and why, and changes it.
func (a *app) identityModal() {
	covered := func() bool { return a.settingsUI.open || a.confirm != nil || a.identity.formOpen || a.gitReady.open }
	a.repositoryFormModalUnder(&a.identity.open, covered, 520, "Git identity", "Who commits in this repository are from", identityIcon, a.identityBody, nil, nil)
}

func (a *app) identityBody() {
	muted := s.TextColor(s.Palette.TextMuted)
	source := func() repository.AuthorSource { trackUI(); return a.userBanner.source }
	ui.DynamicOn(live(func() [2]string { return [2]string{source().Name, source().Email} }), func(who [2]string) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(12), settingsCard(0.55, 3)).Children(func() {
			if who[0] == "" && who[1] == "" {
				ui.Text(tr("Git does not know who you are here.")).Style(muted)
				return
			}
			a.authorAvatarSized(repository.Commit{AuthorName: who[0], AuthorEmail: who[1]}, func() float32 { return 34 })
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(who[0]).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(who[1]).Style(s.SingleLine(true), smallText(1))
				ui.Text(live(a.identitySourceText)).Tooltip(live(func() string { return homeShortPath(source().File) })).
					Style(muted, smallText(1))
			})
		})
	})
	others := func() []gitidentity.Identity {
		trackUI()
		return slices.DeleteFunc(slices.Clone(a.identity.set.Identities), func(identity gitidentity.Identity) bool {
			return identity.Name == "" || identity.Email == "" ||
				strings.EqualFold(identity.Email, a.userBanner.source.Email) && identity.Name == a.userBanner.source.Name
		})
	}
	ui.Show(live(func() bool { return len(others()) > 0 }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(tr("Choose one for this repository alone")).Style(s.FontWeight(s.Bold))
			ui.For(others, identityRowKey, func(identity gitidentity.Identity) {
				label := identityLabel(identity)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 12), settingsCard(0.55, 3)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(label).Style(s.FontWeight(s.Bold), s.SingleLine(true))
						ui.Text(identityAuthor(identity)).Style(muted, smallText(1), s.SingleLine(true))
					})
					navButton(tr("Use here")).Label(trf("Use %s here", label)).Disabled(live(func() bool { return a.actionBusy })).
						OnClick(handler(func() { a.useIdentityHere(identity) }))
				})
			})
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		dialogSecondaryButton(tr("My contributions")).OnClick(handler(func() {
			a.identity.open = false
			a.showOwnContributions()
		}))
		ui.Spacer()
		ui.Show(live(func() bool { return source().Scope == "local" }), func() {
			navButton(tr("Follow my rules")).Tooltip(tr("Remove this repository's own name, email and signing key")).
				Disabled(live(func() bool { return a.actionBusy })).OnClick(handler(a.followIdentityRules))
		})
		ui.Show(live(func() bool { _, elsewhere := a.gitMachine(); return elsewhere }), func() {
			navButton(tr("Default there…")).Label(tr("Default author of that machine")).
				Tooltip(tr("Set the name and email for every repository on that machine")).
				OnClick(handler(func() { a.openMachineGitReady(gitReadyIdentity) }))
		})
		navPrimaryButton(tr("Manage identities")).OnClick(handler(a.manageIdentities))
	})
}

// identityWarningView stands over the commit box while the author looks wrong.
// It never blocks the commit.
func (a *app) identityWarningView() {
	ui.DynamicOn(live(func() identityWarningKey { return a.identity.warning.key() }), func(key identityWarningKey) {
		if key.kind == identityFine {
			return
		}
		warning := ui.Untrack(func() identityWarning { return a.identity.warning })
		ui.Column().Role(ui.RoleStatus).Label(tr("Git identity")).Style(s.Width(s.Fill), s.Gap(7), s.Padding(9, 10), s.NoShrink(true),
			tintedChip(s.Palette.Warning, 0.08, 0.35), cockpitRadius(2)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.Warning))
				ui.Text(warning.text()).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), smallText(1))
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(6), s.Wrap(true)).Children(func() {
				busy := live(func() bool { return a.actionBusy })
				if warning.kind == identityWrong {
					compactTextButton(navButton(tr("Keep"))).Label(tr("Keep this identity here")).
						Tooltip(tr("Do not warn about this email in this repository again")).Disabled(busy).OnClick(handler(a.keepIdentity))
				}
				if warning.hasBetter {
					label := trf("Use %s", identityLabel(warning.better))
					compactTextButton(navButton(label)).Tooltip(trf("Commit here as %s", identityAuthor(warning.better))).
						Disabled(busy).OnClick(handler(func() { a.useIdentityHere(warning.better) }))
					return
				}
				compactTextButton(navButton(tr("Choose identity"))).Disabled(busy).OnClick(handler(a.openIdentity))
			})
		})
	})
}

// identityWarningKey is what the warning shows, for comparing two of them.
type identityWarningKey struct {
	kind                               identityWarningKind
	email, server, label, name, better string
}

func (w identityWarning) key() identityWarningKey {
	return identityWarningKey{w.kind, w.email, w.server, w.better.Label, w.better.Name, w.better.Email}
}

func (w identityWarning) text() string {
	switch {
	case w.kind == identityMissing:
		return tr("Git does not know who you are here.")
	case w.hasBetter:
		return trf("You are committing as %s, but %s is for %s.", w.email, identityLabel(w.better), w.server)
	}
	return trf("You are committing as %s, an identity for another server than %s.", w.email, w.server)
}

// identityChangePreview shows each file with the lines that come and go.
func identityChangePreview(change gitidentity.Change) {
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
			for _, file := range change.Files {
				ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(10), settingsCard(0.55, 3)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(homeShortPath(file.Path)).Tooltip(file.Path).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						switch {
						case file.Remove:
							pillBadge(tr("Deleted"))
						case !file.Existed:
							pillBadge(tr("New file"))
						}
					})
					for _, line := range changedLines(string(file.Before), string(file.After)) {
						color := s.Palette.Success
						if line[0] == '-' {
							color = s.Palette.Danger
						}
						ui.Text(strings.ReplaceAll(line, "\t", "    ")).Style(s.Font("monospace"), smallText(1), s.TextColor(color))
					}
				})
			}
		})
	})
}

// changedLines lists the lines that go and come, marked - and +.
func changedLines(before, after string) []string {
	split := func(text string) []string {
		if text == "" {
			return nil
		}
		return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	old, now := split(before), split(after)
	for len(old) > 0 && len(now) > 0 && old[0] == now[0] {
		old, now = old[1:], now[1:]
	}
	for len(old) > 0 && len(now) > 0 && old[len(old)-1] == now[len(now)-1] {
		old, now = old[:len(old)-1], now[:len(now)-1]
	}
	// common[i][j] is the longest common run of lines from old[i:] and now[j:].
	common := make([][]int, len(old)+1)
	for i := range common {
		common[i] = make([]int, len(now)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(now) - 1; j >= 0; j-- {
			if old[i] == now[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var lines []string
	i, j := 0, 0
	for i < len(old) || j < len(now) {
		switch {
		case i < len(old) && j < len(now) && old[i] == now[j]:
			i, j = i+1, j+1
		case j == len(now) || i < len(old) && common[i+1][j] >= common[i][j+1]:
			lines, i = append(lines, "-"+old[i]), i+1
		default:
			lines, j = append(lines, "+"+now[j]), j+1
		}
	}
	return lines
}
