package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The labels, assignees and milestone of an issue, chosen beside it and in the
// new-issue dialog.

type issueField int

const (
	issueLabels issueField = iota
	issueAssignees
	issueMilestone
	issueFieldCount
)

var milestoneIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 14.2V2"/><path d="M3.5 2.8h8.7l-2 2.9 2 2.9H3.5"/></svg>`))

// errIssueMoved refuses a choice made for an issue that is not on screen now.
const errIssueMoved = forge.Notice("Another issue is on screen now, or is being changed. Close this and choose again")

// noMilestone is the row that takes the milestone off.
func noMilestone() pickItem { return pickItem{name: tr("No milestone"), icon: closeIcon} }

func labelItem(name string, style forge.LabelStyle) pickItem {
	return pickItem{key: name, name: name, label: &style}
}

// issueFieldItems is what the issue has of one field.
func issueFieldItems(issue forge.Issue, field issueField) []pickItem {
	switch field {
	case issueLabels:
		var items []pickItem
		for _, name := range issue.Labels {
			items = append(items, labelItem(name, issue.LabelStyles[name]))
		}
		return items
	case issueAssignees:
		return personItems(issue.Assignees)
	}
	if issue.MilestoneID == "" {
		return []pickItem{noMilestone()}
	}
	return []pickItem{{key: issue.MilestoneID, name: issue.Milestone, icon: milestoneIcon}}
}

// issueFieldChange is the change a choice makes.
func issueFieldChange(field issueField, chosen, added, removed []pickItem) forge.IssueChange {
	names := func(items []pickItem) []string {
		var names []string
		for _, item := range items {
			names = append(names, item.key)
		}
		return names
	}
	switch field {
	case issueLabels:
		return forge.IssueChange{AddLabels: names(added), RemoveLabels: names(removed)}
	case issueAssignees:
		return forge.IssueChange{AddAssignees: pickedPeople(added), RemoveAssignees: pickedPeople(removed)}
	}
	milestone := forge.Milestone{}
	if len(chosen) > 0 && chosen[0].key != "" {
		milestone = forge.Milestone{ID: chosen[0].key, Title: chosen[0].name}
	}
	return forge.IssueChange{Milestone: &milestone}
}

// newIssueChange is what the new-issue dialog's choices set.
func newIssueChange(fields [issueFieldCount][]pickItem) forge.IssueChange {
	change := issueFieldChange(issueLabels, nil, fields[issueLabels], nil)
	change.AddAssignees = pickedPeople(fields[issueAssignees])
	if len(fields[issueMilestone]) > 0 {
		change.Milestone = issueFieldChange(issueMilestone, fields[issueMilestone], nil, nil).Milestone
	}
	return change
}

// issueFieldPicker is what every choice of one field has in common.
func issueFieldPicker(client forge.IssueClient, provider forge.Provider, field issueField) pickerRequest {
	switch field {
	case issueLabels:
		return pickerRequest{
			icon: tagsIcon, title: "Choose labels", search: "Search labels", none: "No labels found", save: "Save",
			read: func(ctx context.Context, _ string) ([]pickItem, bool, error) {
				labels, err := client.IssueLabels(ctx)
				var items []pickItem
				for _, label := range labels {
					items = append(items, labelItem(label.Name, label.Style))
				}
				return items, false, err
			},
		}
	case issueAssignees:
		request := pickerRequest{
			icon: personIcon, title: "Choose assignees", search: "Search people", none: "Nobody found", save: "Save",
			read: func(ctx context.Context, text string) ([]pickItem, bool, error) {
				people, more, err := client.IssueAssignees(ctx, text)
				return personItems(people), more, err
			},
		}
		if provider == forge.GitLab {
			request.hint = "GitLab's free plan takes one assignee for each issue."
		}
		return request
	}
	return pickerRequest{
		icon: milestoneIcon, title: "Choose a milestone", search: "Search milestones", none: "No milestones found", save: "Save", single: true,
		read: func(ctx context.Context, _ string) ([]pickItem, bool, error) {
			milestones, err := client.IssueMilestones(ctx)
			items := []pickItem{noMilestone()}
			for _, milestone := range milestones {
				items = append(items, pickItem{key: milestone.ID, name: milestone.Title, icon: milestoneIcon})
			}
			return items, false, err
		},
	}
}

// issueFieldProblem says why the chosen issue's fields cannot be changed now,
// or "".
func (a *app) issueFieldProblem() string {
	st := &a.issues
	issue, ok := a.selectedIssue()
	switch {
	case a.workspaceTab != sectionIssues:
		return openIssuesFirst
	case st.readOnly != "":
		return st.readOnly
	case !a.canWriteIssues() || a.issueClient() == nil:
		return "Issues cannot be written here"
	case !ok:
		return "Choose an issue first"
	case st.detail == nil || st.detail.Issue.Number != issue.Number:
		return "Wait for the issue to load"
	case st.busy != "":
		return "Wait for the change to finish"
	}
	return ""
}

func (a *app) chooseIssueField(field issueField) {
	if a.issueFieldProblem() != "" {
		return
	}
	issue, generation := a.issues.detail.Issue, a.generation
	request := issueFieldPicker(a.issueClient(), issue.Provider, field)
	request.subject, request.chosen = fmt.Sprintf("#%d %s", issue.Number, issue.Title), issueFieldItems(issue, field)
	request.send = func(chosen, added, removed []pickItem, finished func(error)) {
		// The page behind may have been read again meanwhile.
		current, ok := a.selectedIssue()
		if !ok || generation != a.generation || current.Number != issue.Number || a.issueFieldProblem() != "" {
			finished(errIssueMoved)
			return
		}
		a.changeIssue(issueChange{
			saying: "Applying the change…", done: []string{"Changed the labels", "Changed the assignees", "Changed the milestone"}[field],
			run: func(page context.Context, c forge.IssueClient, issue forge.Issue) error {
				ctx, cancel := hostingWriteContext(page, 0)
				defer cancel()
				return c.EditIssue(ctx, issue, issueFieldChange(field, chosen, added, removed))
			},
			after: func() {
				a.keepLabelStyles(issue.Number, added)
				finished(nil)
			},
			failed: func(err error) {
				// A part of it may have been made.
				if current, ok := a.selectedIssue(); ok && current.Number == issue.Number {
					a.keepLabelStyles(issue.Number, added)
					a.loadIssueDetail(true)
				}
				finished(err)
			},
		})
	}
	a.openPicker(request)
}

// keepLabelStyles notes the colors of labels just added: GitLab names an
// issue's labels without them.
func (a *app) keepLabelStyles(number int, added []pickItem) {
	for i := range a.issues.items {
		if issue := &a.issues.items[i]; issue.Number == number {
			styles := maps.Clone(issue.LabelStyles)
			if styles == nil {
				styles = map[string]forge.LabelStyle{}
			}
			for _, item := range added {
				if item.label != nil && item.label.Color != "" {
					styles[item.key] = *item.label
				}
			}
			issue.LabelStyles = styles
		}
	}
}

// sameIssueFields says that two readings of an issue have the same labels,
// assignees and milestone.
func sameIssueFields(x, y forge.Issue) bool {
	names := func(issue forge.Issue) []string {
		var names []string
		for _, person := range issue.Assignees {
			names = append(names, person.Username)
		}
		slices.Sort(names)
		return names
	}
	return slices.Equal(slices.Sorted(slices.Values(x.Labels)), slices.Sorted(slices.Values(y.Labels))) &&
		slices.Equal(names(x), names(y)) && x.Milestone == y.Milestone
}

// issueFieldButton opens the choice of one field, at the end of its heading.
func (a *app) issueFieldButton(field issueField) func() {
	label := []string{"Choose labels", "Choose assignees", "Choose a milestone"}[field]
	return func() {
		ui.Show(liveBool(a.canWriteIssues), func() {
			flatIconButton(label, label, editIcon, 13, 3, func() bool { return a.issues.busy != "" }, func() { a.chooseIssueField(field) })
		})
	}
}

// newIssueFields are the choices for an issue being written.
func (a *app) newIssueFields() {
	st := &a.issues
	submitting := func() bool { return st.submitting }
	icons := []*ui.SVG{tagsIcon, personIcon, milestoneIcon}
	labels := []string{"Choose labels", "Choose assignees", "Choose a milestone"}
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for _, items := range st.newFields {
			for _, item := range items {
				fmt.Fprintf(&key, "%q", item.key)
			}
			key.WriteByte('\n')
		}
		return key.String()
	}), func(string) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			for field := range issueFieldCount {
				iconTextButtonState(labels[field], labels[field], icons[field], false, submitting, func() { a.chooseNewIssueField(field) })
				for _, item := range st.newFields[field] {
					if item.label != nil {
						styledLabel(item.name, *item.label)
						continue
					}
					ui.Row().Style(s.Align(s.Center), s.Padding(2, 6), cornerRadius(12), tintedChip(s.Palette.Accent, 0.08, 0.35)).Children(func() {
						ui.Text(item.name).Style(smallText(1), s.SingleLine(true))
					})
				}
			}
		})
	})
}

func (a *app) chooseNewIssueField(field issueField) {
	client := a.issueClient()
	if client == nil || a.issues.submitting {
		return
	}
	provider, _, _ := a.newRequestProject()
	request := issueFieldPicker(client, provider, field)
	request.subject, request.chosen = a.issues.newTitle, a.issues.newFields[field]
	request.done = func(chosen, _, _ []pickItem) {
		// To have no milestone is what an issue begins with.
		a.issues.newFields[field] = slices.DeleteFunc(slices.Clone(chosen), func(item pickItem) bool { return item.key == "" })
	}
	a.openPicker(request)
}
