package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

type changeRequestSortChoice struct {
	label string
	field forge.SortField
}

func changeRequestSortChoices(provider forge.Provider) []changeRequestSortChoice {
	choices := []changeRequestSortChoice{
		{"Created date", forge.SortCreated},
		{"Updated date", forge.SortUpdated},
	}
	if provider == forge.GitLab {
		choices = append(choices,
			changeRequestSortChoice{"Merged date", forge.SortMerged},
			changeRequestSortChoice{"Milestone due date", forge.SortMilestoneDue},
			changeRequestSortChoice{"Popularity", forge.SortPopularity},
			changeRequestSortChoice{"Label priority", forge.SortLabelPriority},
			changeRequestSortChoice{"Priority", forge.SortPriority},
			changeRequestSortChoice{"Title", forge.SortTitle},
		)
	}
	return choices
}

func (a *app) openChangeRequestFilters() {
	a.changeRequests.filterDraft = a.changeRequests.filters
	a.changeRequests.filterErr = ""
	a.changeRequests.afterAt = parseFilterDate(a.changeRequests.filters.After)
	a.changeRequests.beforeAt = parseFilterDate(a.changeRequests.filters.Before)
	a.changeRequests.filterOpen = true
	a.loadChangeRequestFacets()
}

// loadChangeRequestFacets fetches the people and labels once per repository, in
// the background, so the dialog opens at once and its fields fill in as they come.
func (a *app) loadChangeRequestFacets() {
	state := &a.changeRequests
	if state.facetsLoaded || state.facetsLoading || a.session == nil || a.hostingNotApplied() {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	a.applyHostingHints(a.session)
	state.facetsLoading = true
	state.facetsToken++
	token, generation := state.facetsToken, a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		facets, err := client.Facets(ctx)
		a.update(func() {
			if token != a.changeRequests.facetsToken || generation != a.generation {
				return
			}
			a.changeRequests.facetsLoading = false
			a.changeRequests.facetsLoaded = err == nil
			a.changeRequests.facets = facets
		})
	}()
}

// changeRequestSuggestions merges what the provider listed with what is
// already known: people and branches seen in the loaded requests, and this
// repository's own branches.
func (a *app) changeRequestSuggestions() (people, branches, labels []string) {
	add := func(list *[]string, value string) {
		if value = strings.TrimSpace(value); value != "" && !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	for _, name := range a.changeRequests.facets.People {
		add(&people, name)
	}
	for _, name := range a.changeRequests.facets.Labels {
		add(&labels, name)
	}
	for _, item := range a.changeRequests.items {
		add(&people, item.Author)
		add(&branches, item.SourceBranch)
		add(&branches, item.TargetBranch)
		for _, label := range item.Labels {
			add(&labels, label)
		}
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.DetachedHead {
			add(&branches, branch.Name)
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			add(&branches, strings.TrimPrefix(branch.Name, remote.Name+"/"))
		}
	}
	slices.Sort(people)
	slices.Sort(branches)
	slices.Sort(labels)
	return people, branches, labels
}

func (a *app) closeChangeRequestFilters() { a.changeRequests.filterOpen = false }

func parseFilterDate(value string) time.Time {
	at, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return time.Time{}
	}
	return at
}

func formatFilterDate(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format("2006-01-02")
}

// filterDateField is an unset field that reads "Any date" until clicked, then a
// date picker with a button that unsets it again.
func filterDateField(label string, value *time.Time, extra func()) {
	ui.Show(live(func() bool { return value.IsZero() }), func() {
		field := navButtonBase().Label(trf("Set %s", label)).Tooltip(tr("Choose a date")).
			OnClick(handler(func() { *value = parseFilterDate(time.Now().Format("2006-01-02")) }))
		field.Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		field.Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Any date")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
		})
	}, func() {
		recordedInput(ui.DateInput(bind(value))).Label(label).Style(s.Grow(1))
		iconButton(trf("Clear %s", label), "Leave this date unset", closeIcon, nil, func() { *value = time.Time{} })
	})
	if extra != nil {
		extra()
	}
}

func (a *app) applyChangeRequestFilters() {
	v := a.changeRequests.filterDraft
	v.After = formatFilterDate(a.changeRequests.afterAt)
	v.Before = formatFilterDate(a.changeRequests.beforeAt)
	if !forge.ValidDate(v.After) || !forge.ValidDate(v.Before) {
		a.changeRequests.filterErr = tr("Dates use the form YYYY-MM-DD.")
		return
	}
	if v.After != "" && v.Before != "" && v.After > v.Before {
		a.changeRequests.filterErr = tr("The start date is after the end date.")
		return
	}
	a.changeRequests.filters = v
	a.changeRequests.filterOpen = false
	a.searchChangeRequests()
}

func (a *app) clearChangeRequestFilters() {
	a.changeRequests.filters = changeRequestFilterValues{}
	a.changeRequests.filterDraft = changeRequestFilterValues{}
	a.changeRequests.search = ""
	a.changeRequests.filterOpen = false
	a.chooseChangeRequestFilter()
}

// recentDate is today minus days, for the quick date buttons.
func recentDate(days int) string {
	return time.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

func (a *app) changeRequestFilterModal() {
	modalOverlay(func() bool { return a.changeRequests.filterOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeChangeRequestFilters))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Filter pull requests"))
			panel.Style(s.Width(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(10),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 8) }))
			panel.OnPressOutside(handler(a.closeChangeRequestFilters))
			panel.Children(a.changeRequestFilterForm)
		})
	})
}

func (a *app) changeRequestFilterForm() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		ui.Text(tr("Filter pull requests")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
		iconButton("Close", "Escape", closeIcon, nil, a.closeChangeRequestFilters)
	})
	draft := &a.changeRequests.filterDraft
	ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			field := func(label, hint string, value *string, placeholder string, options func(people, branches, labels []string) []string) {
				hostingSettingRow(label, hint, func() {
					a.pickerField(label, value, func() []string { return options(a.changeRequestSuggestions()) }, placeholder)
				})
			}
			people := func(people, _, _ []string) []string { return people }
			branches := func(_, branches, _ []string) []string { return branches }
			labels := func(_, _, labels []string) []string { return labels }
			ui.Row().Style(s.Height(20), s.Align(s.Center)).Children(func() {
				ui.Show(live(func() bool { return a.changeRequests.facetsLoading }), func() {
					ui.Text(tr("Loading people and labels…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			})
			field("Author", "Username of who opened it", &draft.Author, tr("Type or pick a username"), people)
			// Bitbucket pull requests have neither assignees nor labels.
			bitbucket := a.changeRequests.provider == forge.Bitbucket
			if !bitbucket {
				field("Assignee", "Username it is assigned to", &draft.Assignee, tr("Type or pick a username"), people)
			}
			field("Reviewer", "Username asked to review", &draft.Reviewer, tr("Type or pick a username"), people)
			field("Source branch", "The branch with the changes", &draft.Source, tr("Type or pick a branch"), branches)
			field("Target branch", "The branch it merges into", &draft.Target, tr("Type or pick a branch"), branches)
			if !bitbucket {
				field("Label", "One label name", &draft.Label, tr("Type or pick a label"), labels)
			}
			hostingSettingRow("Updated after", "Only requests updated on or after this date. Leave unset for no limit.", func() {
				filterDateField(tr("Updated after"), &a.changeRequests.afterAt, func() {
					for _, days := range []int{7, 30, 90} {
						navButton(strconv.Itoa(days) + "d").Tooltip(trf("Last %d days", days)).
							OnClick(handler(func() { a.changeRequests.afterAt = parseFilterDate(recentDate(days)) }))
					}
				})
			})
			hostingSettingRow("Updated before", "Only requests updated on or before this date. Leave unset for no limit.", func() {
				filterDateField(tr("Updated before"), &a.changeRequests.beforeAt, nil)
			})
			hostingSettingRow("Drafts", "Include or leave out drafts", func() {
				names := []string{tr("Any"), tr("Only drafts"), tr("Exclude drafts")}
				chosen := bindFunc(func() string { return names[draft.Draft] }, func(v string) {
					draft.Draft = max(0, slices.Index(names, v))
				})
				recordedInput(ui.Select(chosen, names)).Label(tr("Draft filter")).Style(s.Grow(1))
			})
			hostingSettingRow("Sort by", "Order returned by the hosting provider", func() {
				choices := changeRequestSortChoices(a.changeRequests.provider)
				fields := make([]string, len(choices))
				for i, choice := range choices {
					fields[i] = tr(choice.label)
				}
				chosenField := bindFunc(func() string {
					field := draft.OrderBy
					if field == "" {
						field = forge.SortUpdated
					}
					for _, choice := range choices {
						if choice.field == field {
							return tr(choice.label)
						}
					}
					return tr("Updated date")
				}, func(v string) {
					if i := slices.Index(fields, v); i >= 0 {
						draft.OrderBy = choices[i].field
					}
				})
				recordedInput(ui.Select(chosenField, fields)).Label(tr("Sort field")).Style(s.Grow(1))
				directions := []string{tr("Descending"), tr("Ascending")}
				direction := bindFunc(func() string {
					if draft.Sort == forge.SortAscending {
						return directions[1]
					}
					return directions[0]
				}, func(v string) {
					draft.Sort = forge.SortDescending
					if v == directions[1] {
						draft.Sort = forge.SortAscending
					}
				})
				recordedInput(ui.Select(direction, directions)).Label(tr("Sort direction")).Style(s.Width(150))
			})
		})
	})
	ui.Show(live(func() bool { return a.changeRequests.filterErr != "" }), func() {
		ui.Text(live(func() string { return a.changeRequests.filterErr })).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Clear all")).OnClick(handler(a.clearChangeRequestFilters))
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeChangeRequestFilters))
		navPrimaryButton(tr("Apply")).OnClick(handler(a.applyChangeRequestFilters))
	})
}

// pickerField is a text field with a drop-down list: a click or Down shows
// every option, typing narrows them, and any text can still be entered.
func (a *app) pickerField(label string, value *string, options func() []string, placeholder string) {
	box := ui.ComboboxBase(bind(value))
	box.Input.Placeholder(placeholder).Label(tr(label)).Style(s.Grow(1), s.Padding(7, 10), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	box.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.MaxHeight(260), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		box.Empty(func() {
			ui.Text(tr("No suggestions")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(6, 10))
		})
		shown := func() []string {
			trackUI()
			typed := strings.ToLower(strings.TrimSpace(box.Filter()))
			var matching []string
			for _, option := range options() {
				if len(matching) < 80 && (typed == "" || strings.Contains(strings.ToLower(option), typed)) {
					matching = append(matching, option)
				}
			}
			return matching
		}
		ui.ScrollView().Children(func() {
			ui.Column().Children(func() {
				ui.For(shown, func(option string) string { return option }, func(option string) {
					item := box.Item(option)
					item.Style(s.Padding(6, 10), s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius - 2) }))
					item.Children(func() { ui.Text(option).Style(s.MaxLines(1)) })
				})
			})
		})
	})
}
