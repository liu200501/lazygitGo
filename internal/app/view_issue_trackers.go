package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The issue trackers in the Git setup: which of them the repository
// uses, and the dialog that adds one from the address of any of its issues.

// issueTrackerExample shows what an issue of the tracker looks like and where
// it leads.
func issueTrackerExample(t issueTracker) string {
	if t.Link == "" {
		return t.ListURL
	}
	name, id := "#1234", "1234"
	if len(t.Keys) > 0 {
		name = t.Keys[0] + "-123"
		id = name
	}
	address, ok := issueAddress(t.Link, id)
	if !ok {
		return ""
	}
	return name + " → " + address
}

func (a *app) issueTrackerRows() {
	repoKey := a.hostingAccess.repoKey
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		hint := "Where the numbers in descriptions and titles lead. Open these settings from a repository to choose for it."
		if repoKey != "" {
			hint = "Choose where this repository's issues are. Other repositories keep their own choice."
		}
		ui.Text(tr(hint)).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0))
		iconTextButton("Add", "Add an issue tracker", plusIcon, false, a.addIssueTracker)
	})
	type shape struct{ sources, trackers string }
	ui.DynamicOn(live(func() shape {
		var trackers strings.Builder
		for _, t := range a.settings.IssueTrackers {
			trackers.WriteString(t.ID + "\x00" + t.Name + "\x00" + issueTrackerExample(t) + "\n")
		}
		return shape{strings.Join(a.issueSourcesOf(repoKey), " "), trackers.String()}
	}), func(shape) {
		sources := a.issueSourcesOf(repoKey)
		if repoKey != "" || len(a.settings.IssueTrackers) > 0 {
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(190)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
					if repoKey != "" {
						a.issueSourceRow(repoKey, issueHostSource, tr("This repository's Git host"), tr("Its own issues, which also show on the Issues page"),
							slices.Contains(sources, issueHostSource), nil)
					}
					for _, t := range a.settings.IssueTrackers {
						a.issueSourceRow(repoKey, t.ID, t.Name, issueTrackerExample(t), slices.Contains(sources, t.ID), &t)
					}
				})
			})
		}
		note := ""
		switch {
		case repoKey == "":
		case len(sources) == 0:
			note = tr("Nothing is chosen: issue numbers are not links, and there is no Issues page for this repository.")
		case !slices.Contains(sources, issueHostSource):
			note = tr("Issues open in your browser. This repository has no Issues page in the app.")
		}
		if note != "" {
			ui.Text(note).Style(muted, smallText(1))
		}
	})
}

// issueSourceRow is one place for issues; with a repository it is a check box.
func (a *app) issueSourceRow(repoKey, id, name, example string, chosen bool, tracker *issueTracker) {
	var row ui.Element
	border := s.Palette.Border
	if repoKey != "" {
		row = navButtonBase().Role(ui.RoleCheckBox).Checked(chosen).Label(trf("Use issues of %s", name)).
			OnClick(handler(func() { a.toggleIssueSource(repoKey, id) }))
		row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		if chosen {
			border = s.Palette.Accent.Alpha(0.6)
			row.Style(s.Background(s.Palette.Accent.Alpha(0.12)), s.Checked(s.Background(s.Palette.Accent.Alpha(0.12)), s.TextColor(s.Palette.Text)))
		}
	} else {
		row = ui.Row()
	}
	row.Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(7, 10), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius)) }))
	row.Children(func() {
		if repoKey != "" {
			ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if chosen {
					ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
				}
			})
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1), s.Align(s.Start)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
			ui.Text(example).Tooltip(example).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.MinWidth(0))
		})
		if tracker == nil {
			return
		}
		t := *tracker
		edit, remove := trf("Edit issue tracker %s", t.Name), trf("Delete issue tracker %s", t.Name)
		flatIconButton(edit, edit, editIcon, 14, 6, nil, func() { a.editIssueTracker(t) })
		flatIconButton(remove, remove, trashIcon, 14, 6, nil, func() { a.confirmDeleteIssueTracker(t) })
	})
}

// --- the dialog ---

type issueTrackerEditState struct {
	open bool
	id   string // "" for a new one
	// sample is the pasted address the rest is worked out from.
	sample, name, link, keys, list, err string
	// named says the user wrote the name, which a new sample then leaves.
	named bool
}

func (a *app) addIssueTracker() { a.issueTrackerEdit = issueTrackerEditState{open: true} }

func (a *app) editIssueTracker(t issueTracker) {
	a.issueTrackerEdit = issueTrackerEditState{open: true, id: t.ID, name: t.Name, named: true, link: t.Link,
		keys: strings.Join(t.Keys, ", "), list: t.ListURL}
}

func (a *app) closeIssueTrackerEditor() { a.issueTrackerEdit = issueTrackerEditState{} }

// setIssueSample fills the form from the address of one issue.
func (a *app) setIssueSample(address string) {
	edit := &a.issueTrackerEdit
	edit.sample, edit.err = address, ""
	if strings.TrimSpace(address) == "" {
		return
	}
	t, ok := trackerFromAddress(address)
	if !ok {
		edit.err = tr("No issue number was found in this address. Paste the full address of one issue.")
		return
	}
	edit.link, edit.keys, edit.list = t.Link, strings.Join(t.Keys, ", "), t.ListURL
	if !edit.named {
		edit.name = t.Name
	}
}

func (a *app) issueTrackerDraft() issueTracker {
	edit := &a.issueTrackerEdit
	return issueTracker{ID: edit.id, Name: strings.TrimSpace(edit.name), Link: normalizeIssueLink(edit.link),
		ListURL: strings.TrimSpace(edit.list), Keys: normalizeIssueKeys(strings.Split(edit.keys, ","))}
}

func (a *app) saveIssueTracker() {
	edit := &a.issueTrackerEdit
	t := a.issueTrackerDraft()
	if _, ok := issueAddress(t.Link, "1234"); t.Link == "" && t.ListURL == "" || t.Link != "" && !ok || hostingHostname(t.Link+t.ListURL) == "" {
		edit.err = tr("Enter the web address of an issue, starting with https://.")
		return
	}
	if t.ListURL != "" && (!ui.SafeToOpen(t.ListURL) || hostingHostname(t.ListURL) == "") {
		edit.err = tr("The issue list must be a web address starting with https://.")
		return
	}
	if strings.TrimSpace(edit.keys) != "" && len(t.Keys) == 0 {
		edit.err = tr("Project keys are capital letters, such as ABC in ABC-123.")
		return
	}
	if t.Name == "" {
		t.Name = issueTrackerDefaultName(t)
	}
	repoKey := a.hostingAccess.repoKey
	trackers := slices.Clone(a.settings.IssueTrackers)
	if at := issueTrackerIndex(trackers, t.ID); t.ID != "" && at >= 0 {
		t.Name = uniqueIssueTrackerName(trackers, t.Name, t.ID)
		trackers[at] = t
		a.settings.IssueTrackers = trackers
	} else {
		t.ID = adoptIssueTracker(&trackers, t)
		a.settings.IssueTrackers = trackers
		if repoKey != "" {
			a.closeIssueTrackerEditor()
			a.chooseIssues(repoKey, withIssueSource(a.issueSourcesOf(repoKey), t.ID, trackers))
			return
		}
	}
	a.closeIssueTrackerEditor()
	a.issueSettingsChanged()
}

func (a *app) issueTrackerEditorModal() {
	edit := &a.issueTrackerEdit
	title := func() string {
		if edit.id == "" {
			return "Add an issue tracker"
		}
		return "Edit issue tracker"
	}
	a.hostingDialog(func() bool { return a.hostingAccess.open && edit.open }, 560, title, a.closeIssueTrackerEditor, func() {
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(issueIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
			ui.Text(tr(title())).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
			iconButton("Close", "Escape", closeIcon, nil, a.closeIssueTrackerEditor)
		})
		field := func(label string, value *ui.Signal[string], placeholder string) ui.Element {
			input := textInput(value).Placeholder(placeholder)
			return recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(tr("Paste the address of any issue")).Style(s.FontWeight(s.Bold))
			field("Address of an issue", bindFunc(func() string { return edit.sample }, a.setIssueSample),
				example("https://tracker.example.com/view?id=1234")).AutoFocus()
			ui.Text(tr("The rest is worked out from it. Change it only if the example below is wrong.")).Style(muted, smallText(1))
		})
		hostingSettingRow("Name", "How this tracker is called in the list of trackers", func() {
			field("Name of the issue tracker", bindFunc(func() string { return edit.name }, func(v string) {
				edit.name, edit.named = v, strings.TrimSpace(v) != ""
			}), example("Jira"))
		})
		hostingSettingRow("Issue address", "The address of an issue, with {id} in the place of its number", func() {
			field("Issue address", bind(&edit.link), example("https://tracker.example.com/view?id={id}"))
		})
		hostingSettingRow("Project keys", "Only for issues such as ABC-123: the part before the dash, several with commas. Leave it empty for issues such as #1234", func() {
			field("Project keys", bind(&edit.keys), example("ABC"))
		})
		hostingSettingRow("Issue list", "Optional: the page the Issues button opens. Left empty, it opens the tracker's home page", func() {
			field("Issue list", bind(&edit.list), example("https://tracker.example.com/issues"))
		})
		preview := func() string {
			t := a.issueTrackerDraft()
			if t.Link == "" {
				return ""
			}
			return issueTrackerExample(t)
		}
		ui.Show(live(func() bool { return preview() != "" }), func() {
			ui.Text(live(preview)).Style(s.Width(s.Fill), s.Padding(8, 10), s.Background(s.Palette.Surface), hostingRadius(),
				s.Font("monospace"), smallText(1))
		})
		ui.Show(live(func() bool { return edit.err != "" }), func() {
			ui.Text(live(func() string { return edit.err })).Style(s.TextColor(s.Palette.Danger), smallText(1))
		})
		ui.Show(live(func() bool { return edit.id != "" && a.issueTrackerUses(edit.id) > 1 }), func() {
			ui.Text(live(func() string {
				return trf("Used by %d repositories; changes apply to all of them.", a.issueTrackerUses(edit.id))
			})).Style(muted, smallText(1))
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeIssueTrackerEditor))
			save := "Save"
			if edit.id == "" && a.hostingAccess.repoKey != "" {
				save = "Save & use"
			}
			confirmTextButton(save, "Save the issue tracker", false,
				func() bool { return strings.TrimSpace(edit.link+edit.list) == "" }, a.saveIssueTracker)
		})
	})
}

// --- the suggestion ---

// issueSuggestion asks, over a request, whether its repository uses the issue
// tracker its neighbours do. It never chooses by itself.
func (a *app) issueSuggestion() {
	ui.DynamicOn(live(func() string { _, name, _ := a.suggestedIssues(); return name }), func(name string) {
		if name == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(5, 6, 5, 12), s.NoShrink(true), s.Wrap(true),
			s.BorderWidth(1), hostingRadius(), tintedChip(s.Palette.Accent, 0.10, 0.45)).Children(func() {
			ui.Icon(issueIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(trf("Other repositories of this group have their issues in %s. Does this one too?", name)).Style(s.Grow(1), s.Basis(240), s.MinWidth(0))
			answer := func(label string, primary bool, sources func(issueChoice) []string) {
				button := navButton
				if primary {
					button = navPrimaryButton
				}
				button(tr(label)).OnClick(handler(func() {
					if choice, _, ok := a.suggestedIssues(); ok {
						a.chooseIssues(hostingBindingKey(a.remoteWebRepositoryKey()), sources(choice))
					}
				}))
			}
			answer("Not here", false, func(issueChoice) []string { return []string{issueHostSource} })
			answer("Use it here", true, func(choice issueChoice) []string { return choice.Sources })
		})
	})
}
