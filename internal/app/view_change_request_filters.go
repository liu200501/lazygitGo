package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

type changeRequestSortChoice struct {
	label string
	field forge.SortField
}

func changeRequestSortChoices(provider forge.Provider) []changeRequestSortChoice {
	if provider == forge.Gerrit {
		return []changeRequestSortChoice{{"Updated date", forge.SortUpdated}}
	}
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
	a.changeRequests.filterTab = a.changeRequests.filter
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
			if err != nil && ctx.Err() == nil {
				a.notify("warning", "The filter suggestions could not be read", safeError(err))
			}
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
	if a.changeRequests.filterErr = filterDatesProblem(v.After, v.Before); a.changeRequests.filterErr != "" {
		return
	}
	a.changeRequests.filters, a.changeRequests.filter = v, a.changeRequests.filterTab
	a.changeRequests.filterOpen = false
	a.searchChangeRequests()
}

// clearChangeRequestFilters drops the filters in force. What the search box holds
// is not one of them and stays.
func (a *app) clearChangeRequestFilters() {
	a.changeRequests.filters = changeRequestFilterValues{}
	a.changeRequests.filterDraft = changeRequestFilterValues{}
	a.changeRequests.filterOpen = false
	a.chooseChangeRequestFilter()
}

// clearChangeRequestFilterForm empties the dialog, but for the state, which is a
// tab and no filter; Apply is what searches.
func (a *app) clearChangeRequestFilterForm() {
	a.changeRequests.filterDraft = changeRequestFilterValues{}
	a.changeRequests.afterAt, a.changeRequests.beforeAt = time.Time{}, time.Time{}
	a.changeRequests.filterErr = ""
}

// requestFilterViewer is the reader's own username on the host, "" until known.
func (a *app) requestFilterViewer() string {
	if viewer := a.changeRequests.facets.Viewer; viewer != "" {
		return viewer
	}
	return a.changeRequests.viewer
}

// recentDate is today minus days, for the quick date buttons.
func recentDate(days int) string {
	return time.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

func changeRequestFilterTitle(provider forge.Provider) string {
	if provider == forge.Gerrit {
		return "Filter changes"
	}
	return "Filter pull requests"
}

func (a *app) changeRequestFilterModal() {
	state := &a.changeRequests
	var states []string
	for _, tab := range changeRequestFilters {
		states = append(states, tab.label)
	}
	a.hostingFilterDialog(hostingFilterDialog{
		id: "request-filters", open: func() bool { return state.filterOpen },
		title:   func() string { return changeRequestFilterTitle(state.provider) },
		loading: func() bool { return state.facetsLoading }, problem: func() string { return state.filterErr },
		fields: a.changeRequestFilterFields, states: states, state: &state.filterTab,
		apply: a.applyChangeRequestFilters, clear: a.clearChangeRequestFilterForm, close: a.closeChangeRequestFilters,
	})
}

func (a *app) changeRequestFilterFields() {
	draft := &a.changeRequests.filterDraft
	field := func(label, hint string, value *string, placeholder string, options func(people, branches, labels []string) []string) {
		hostingSettingRow(label, hint, func() {
			a.pickerField(label, value, func() []string { return options(a.changeRequestSuggestions()) }, placeholder)
		})
	}
	person := func(label, hint string, value *string) {
		a.filterPersonRow(label, hint, value, func() []string {
			people, _, _ := a.changeRequestSuggestions()
			return people
		}, a.requestFilterViewer)
	}
	branches := func(_, branches, _ []string) []string { return branches }
	labels := func(_, _, labels []string) []string { return labels }
	// Bitbucket pull requests have neither assignees nor labels. Gerrit
	// additionally has no source branch: its destination is Target.
	bitbucket := a.changeRequests.provider == forge.Bitbucket
	gerrit := a.changeRequests.provider == forge.Gerrit
	authorHint := "Username of who opened it"
	if gerrit {
		authorHint = "Username of the Gerrit change owner"
	}
	person("Author", authorHint, &draft.Author)
	if !bitbucket && !gerrit {
		person("Assignee", "Username it is assigned to", &draft.Assignee)
	}
	reviewerHint := "Username asked to review"
	if a.changeRequests.provider == forge.GitHub {
		reviewerHint = "Username asked to review, or who has reviewed"
	}
	person("Reviewer", reviewerHint, &draft.Reviewer)
	if !gerrit {
		field("Source branch", "The branch with the changes", &draft.Source, tr("Type or pick a branch"), branches)
	}
	field("Target branch", "The branch it merges into", &draft.Target, tr("Type or pick a branch"), branches)
	if !bitbucket {
		label, hint, placeholder := "Label", "One label name", tr("Type or pick a label")
		if gerrit {
			label, hint, placeholder = "Hashtag", "One Gerrit hashtag", tr("Type or pick a hashtag")
		}
		field(label, hint, &draft.Label, placeholder, labels)
	}
	filterUpdatedRows("Only requests updated on or after this date. Leave unset for no limit.",
		"Only requests updated on or before this date. Leave unset for no limit.", &a.changeRequests.afterAt, &a.changeRequests.beforeAt)
	hostingSettingRow("Drafts", "Include or leave out drafts", func() {
		names := []string{tr("Any"), tr("Only drafts"), tr("Exclude drafts")}
		chosen := bindFunc(func() string { return names[draft.Draft] }, func(v string) {
			draft.Draft = max(0, slices.Index(names, v))
		})
		recordedInput(selectField(chosen, names)).Label(tr("Draft filter")).Style(s.Grow(1))
	})
	filterSortRow(changeRequestSortChoices(a.changeRequests.provider), &draft.OrderBy, &draft.Sort, gerrit)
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
					item.Style(s.Padding(6, 10), themed(func(t *ui.Theme) s.Attr { return s.Checked(s.Background(onColor(t)), s.TextColor(t.AccentText)) }),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius - 2)) }))
					item.Children(func() { ui.Text(option).Style(s.MaxLines(1)) })
				})
			})
		})
	})
}
