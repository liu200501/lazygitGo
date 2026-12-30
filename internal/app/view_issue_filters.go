package app

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// issueFilterValues are the filters of the issue list beyond its tabs and its
// search box, as typed.
type issueFilterValues struct {
	Author, Assignee, Label, Milestone, After, Before string
	OrderBy                                           forge.SortField
	Sort                                              forge.SortDirection
}

// issueFilterState is the filter in force and the dialog that sets it.
type issueFilterState struct {
	applied, draft issueFilterValues
	open           bool
	err            string
	tab            int // the tab the dialog goes to
	// afterAt and beforeAt back the date pickers; zero means not set.
	afterAt, beforeAt time.Time
	// facets and milestones are the names to choose from, read once.
	facets          forge.Facets
	milestones      []string
	sorts           []forge.SortField
	loaded, loading bool
}

var issueSortLabels = map[forge.SortField]string{
	forge.SortCreated: "Created date", forge.SortUpdated: "Updated date", forge.SortComments: "Number of comments",
	forge.SortMilestoneDue: "Milestone due date", forge.SortPopularity: "Popularity", forge.SortLabelPriority: "Label priority",
	forge.SortPriority: "Priority", forge.SortTitle: "Title",
}

func issueSortChoices(fields ...forge.SortField) []changeRequestSortChoice {
	var choices []changeRequestSortChoice
	for _, field := range fields {
		choices = append(choices, changeRequestSortChoice{issueSortLabels[field], field})
	}
	return choices
}

// parts names each filter in force, one text for each.
func (v issueFilterValues) parts() []string {
	parts := filterParts(filterPart{"Author", v.Author}, filterPart{"Assignee", v.Assignee}, filterPart{"Label", v.Label},
		filterPart{"Milestone", v.Milestone}, filterPart{"Updated after", v.After}, filterPart{"Updated before", v.Before})
	if order := filterOrderPart(issueSortChoices(v.OrderBy, forge.SortUpdated), v.OrderBy, v.Sort); order != "" {
		parts = append(parts, order)
	}
	return parts
}

// issuesNewestFirst says that the list on screen has the last change first. Gitea
// has the newest issue first instead, whatever it is asked for.
func (a *app) issuesNewestFirst() bool {
	v := a.issues.filters.applied
	return a.issueProvider() != forge.Gitea && (v.OrderBy == "" || v.OrderBy == forge.SortUpdated) && v.Sort != forge.SortAscending
}

// issueQuery is what the list on screen was asked for.
func (a *app) issueQuery() forge.IssueQuery {
	st := &a.issues
	v := st.filters.applied
	return forge.IssueQuery{
		State: issueStateTabs[st.filter].filter, Text: st.applied, Author: v.Author, Assignee: v.Assignee, Label: v.Label,
		Milestone: v.Milestone, UpdatedAfter: v.After, UpdatedBefore: v.Before, OrderBy: v.OrderBy, Sort: v.Sort,
	}
}

// issueProvider is the service the issues are read from.
func (a *app) issueProvider() forge.Provider {
	if items := a.issues.items; len(items) > 0 {
		return items[0].Provider
	}
	provider, _, _ := a.newRequestProject()
	return provider
}

func (a *app) canFilterIssues() bool { return a.issueClient() != nil && !a.issues.unsupported }

func (a *app) openIssueFilters() {
	if !a.canFilterIssues() {
		return
	}
	f := &a.issues.filters
	f.draft, f.tab, f.err, f.open = f.applied, a.issues.filter, "", true
	f.afterAt, f.beforeAt = parseFilterDate(f.applied.After), parseFilterDate(f.applied.Before)
	a.loadIssueFacets()
}

func (a *app) closeIssueFilters() { a.issues.filters.open = false }

// loadIssueFacets reads the names to choose from once per repository, behind
// the open dialog.
func (a *app) loadIssueFacets() {
	f := &a.issues.filters
	runner, ok := a.session.(forgeCommandSession)
	if f.loaded || f.loading || !ok || a.hostingNotApplied() {
		return
	}
	a.applyHostingHints(a.session)
	f.loading = true
	generation, ctx := a.generation, a.issueWorkContext()
	client, issues := forge.NewCLIClient(runner), a.issueClient()
	go func() {
		defer a.recoverBackground()
		var reads sync.WaitGroup
		var milestones []string
		var sorts []forge.SortField
		reads.Go(func() {
			defer a.recoverBackground()
			sorts = issues.IssueSorts(ctx)
		})
		reads.Go(func() {
			defer a.recoverBackground()
			// Without them a milestone can still be typed.
			open, _ := issues.IssueMilestones(ctx)
			for _, milestone := range open {
				milestones = append(milestones, milestone.Title)
			}
		})
		facets, err := client.Facets(ctx)
		reads.Wait()
		a.update(func() {
			if generation != a.generation || ctx.Err() != nil {
				return
			}
			f := &a.issues.filters
			f.loading, f.loaded = false, err == nil
			f.facets, f.milestones, f.sorts = facets, milestones, sorts
			if err != nil {
				a.notify("warning", "The filter suggestions could not be read", safeError(err))
			}
		})
	}()
}

// issueSuggestions are what the server listed, and what the loaded issues name.
func (a *app) issueSuggestions() (people, labels, milestones []string) {
	st := &a.issues
	add := func(list *[]string, value string) {
		if value = strings.TrimSpace(value); value != "" && !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	people, labels = slices.Clone(st.filters.facets.People), slices.Clone(st.filters.facets.Labels)
	milestones = slices.Clone(st.filters.milestones)
	for _, issue := range st.items {
		add(&people, issue.Author)
		for _, person := range issue.Assignees {
			add(&people, person.Username)
		}
		for _, label := range issue.Labels {
			add(&labels, label)
		}
		add(&milestones, issue.Milestone)
	}
	slices.Sort(people)
	slices.Sort(labels)
	slices.Sort(milestones)
	return people, labels, milestones
}

func (a *app) applyIssueFilters() {
	f := &a.issues.filters
	v := f.draft
	for _, text := range []*string{&v.Author, &v.Assignee, &v.Label, &v.Milestone} {
		*text = strings.TrimSpace(*text)
	}
	v.After, v.Before = formatFilterDate(f.afterAt), formatFilterDate(f.beforeAt)
	if f.err = filterDatesProblem(v.After, v.Before); f.err != "" {
		return
	}
	f.applied, f.open, a.issues.filter = v, false, f.tab
	a.chooseIssueFilter()
}

// clearIssueFilters drops the filters in force. What the search box holds is not
// one of them and stays.
func (a *app) clearIssueFilters() {
	f := &a.issues.filters
	f.applied, f.draft, f.open = issueFilterValues{}, issueFilterValues{}, false
	a.chooseIssueFilter()
}

// clearIssueFilterForm empties the dialog, but for the state, which is a tab and
// no filter; Apply is what searches.
func (a *app) clearIssueFilterForm() {
	f := &a.issues.filters
	f.draft, f.err = issueFilterValues{}, ""
	f.afterAt, f.beforeAt = time.Time{}, time.Time{}
}

func (a *app) issueFilterModal() {
	f := &a.issues.filters
	var states []string
	for _, tab := range issueStateTabs {
		states = append(states, tab.label)
	}
	a.hostingFilterDialog(hostingFilterDialog{
		id: "issue-filters", open: func() bool { return f.open }, title: func() string { return "Filter issues" },
		loading: func() bool { return f.loading }, problem: func() string { return f.err },
		fields: a.issueFilterFields, states: states, state: &f.tab,
		apply: a.applyIssueFilters, clear: a.clearIssueFilterForm, close: a.closeIssueFilters,
	})
}

func (a *app) issueFilterFields() {
	f := &a.issues.filters
	people := func() []string {
		people, _, _ := a.issueSuggestions()
		return people
	}
	viewer := func() string { return f.facets.Viewer }
	a.filterPersonRow("Author", "Username of who opened it", &f.draft.Author, people, viewer)
	a.filterPersonRow("Assignee", "Username it is assigned to", &f.draft.Assignee, people, viewer)
	hostingSettingRow("Label", "One label name", func() {
		a.pickerField("Label", &f.draft.Label, func() []string {
			_, labels, _ := a.issueSuggestions()
			return labels
		}, tr("Type or pick a label"))
	})
	hostingSettingRow("Milestone", "The title of one milestone", func() {
		a.pickerField("Milestone", &f.draft.Milestone, func() []string {
			_, _, milestones := a.issueSuggestions()
			return milestones
		}, tr("Type or pick a milestone"))
	})
	filterUpdatedRows("Only issues updated on or after this date. Leave unset for no limit.",
		"Only issues updated on or before this date. Leave unset for no limit.", &f.afterAt, &f.beforeAt)
	// Forgejo has an order to choose, and Gitea none: the server has to say.
	provider := a.issueProvider()
	sorts := func() []forge.SortField {
		if provider == forge.Gitea {
			return f.sorts
		}
		return forge.ProviderIssueSorts(provider)
	}
	ui.DynamicOn(live(func() bool { return len(sorts()) > 0 }), func(known bool) {
		if known {
			filterSortRow(issueSortChoices(sorts()...), &f.draft.OrderBy, &f.draft.Sort, false)
		}
	})
}
