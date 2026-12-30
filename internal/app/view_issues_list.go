package app

import (
	"fmt"

	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	issueDoneIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6"/><path d="m5.4 8.2 1.8 1.8 3.5-3.8"/></svg>`))
	issueOpenIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"><circle cx="8" cy="8" r="6"/><circle cx="8" cy="8" r="1.6" fill="currentColor" stroke="none"/></svg>`))
	issueCommentIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M2.5 3.5h11v7.5H7.5L4.5 13.5V11h-2z"/></svg>`))
)

// issueStateLook is how an issue's state reads: its word, color and glyph.
func issueStateLook(state forge.State) (label string, color s.Color, icon *ui.SVG) {
	if state == forge.StateClosed {
		return tr("Closed"), s.Palette.Accent, issueDoneIcon
	}
	return tr("Open"), s.Palette.Success, issueOpenIcon
}

func (a *app) issuesView() {
	// Known by the time a comment box shows, which would else be made twice.
	a.uploads()
	a.collapsibleContentPaneSplit(a.issuesListWidth(), &a.workspacePaneCollapsed[sectionIssues],
		"Expand list pane", a.issueListPane, a.issueDetailPane)
}

func (a *app) issueListPane() {
	st := &a.issues
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(issueIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Issues")).Style(s.FontWeight(s.Bold))
			// The tabs give the totals once those are known.
			ui.Show(liveBool(func() bool { return len(st.items) > 0 && st.counts == nil }), func() {
				pillBadge(live(func() string {
					if st.next != "" {
						return strconv.Itoa(len(st.items)) + "+"
					}
					return strconv.Itoa(len(st.items))
				}))
			})
			create := buttonAction("New issue", "Open a new issue in this project", plusIcon, 14, 3, 2,
				func() bool { return st.loading || st.unsupported || !a.canWriteIssues() }, a.openNewIssue)
			browse := a.requestPageAction("Open in browser", "Open this project's issues in your browser", externalLinkIcon, 3, a.issuesWebURL)
			filterIssues := filterAction("Filter by author, assignee, label, milestone or date",
				func() bool { return len(st.filters.applied.parts()) > 0 }, a.openIssueFilters)
			filterIssues.show = a.canFilterIssues
			headerActions([]headerAction{
				refreshAction(listRefresh{label: "Refresh issues", tooltip: "Reload the issues from the server",
					busy: func() bool { return st.loading }, run: a.refreshIssues}, 1),
				create,
				browse,
				buttonAction("Connect host", "Set the server address and access token", settingsIcon, 14, 3, 4, nil, a.openHostingAccess),
				filterIssues,
			}, nil, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionIssues], "Collapse list pane") })
		})
		ui.Show(liveBool(func() bool { return len(a.hostedProjects()) > 1 }), a.hostedProjectLine)
		a.readOnlyLine(func() string {
			if !st.loaded || st.err != "" {
				return ""
			}
			return st.readOnly
		})
		a.issueStateTabRow()
		query := bindFunc(func() string { return st.search }, func(v string) {
			st.search = v
			// Emptying the box drops the search at once.
			if strings.TrimSpace(v) == "" && st.applied != "" {
				a.chooseIssueFilter()
			}
		})
		input := searchField(query).Placeholder(tr("Search title or description")).OnSubmit(handler(a.chooseIssueFilter))
		recordedField(input.Element).Label(tr("Search issues")).Style(s.Width(s.Fill), s.NoShrink(true))
		filterBadgeRow(func() []string { return st.filters.applied.parts() }, func() {
			clearFilterButton("Clear all filters", a.clearIssueFilters)
		})
		type face struct {
			kind int
			err  string
		}
		ui.DynamicOn(live(func() face {
			switch {
			case st.err != "":
				return face{requestListFailed, st.err}
			case len(st.items) > 0:
				return face{kind: requestListShown}
			case st.loading || !st.loaded:
				return face{kind: requestListLoading}
			}
			return face{kind: requestListEmpty}
		}), func(now face) {
			switch now.kind {
			case requestListLoading:
				loadingPane("Fetching", "Fetching…")
			case requestListFailed:
				a.issueListProblem(now.err)
			case requestListEmpty:
				title, hint := "No open issues", "Nothing is waiting. New issues show up here."
				if st.applied != "" || issueStateTabs[st.filter].filter != forge.FilterOpen {
					title, hint = "No matching issues", "Try another state or search."
				}
				if len(st.filters.applied.parts()) > 0 {
					title, hint = "No matching issues", "Try another state or search, or clear the filters."
				}
				issueEmpty(checkCircleIcon, s.Palette.Success, tr(title), tr(hint), a.otherHostedProjects)
				skippedEntriesNote(func() []int { return st.skipped })
			default:
				st.list.LoadMore, st.list.MayLoad = a.loadMoreIssues, a.mayLoadMoreIssues
				st.list.Selected = &st.selected
				st.list.Chosen = func(int) { a.loadIssueDetail(false) }
				a.keyboardList(&st.list, func() []forge.Issue { return st.items },
					func(i forge.Issue) int { return i.Number }, a.issueRow).
					Style(s.Grow(1), s.MinHeight(0), s.Gap(hostingRowGap))
				hostingListFoot(func() bool { return st.loading || st.loadingMore }, &st.moreErr, a.loadMoreIssues)
				skippedEntriesNote(func() []int { return st.skipped })
			}
		})
	})
}

// hideIssuesButton drops the page from this repository's sidebar.
func (a *app) hideIssuesButton() {
	navButton(tr("Hide Issues")).Tooltip(tr("Leave Issues out of this repository's sidebar")).OnClick(handler(a.hideIssuesHere))
}

// issueListProblem says why there is no list, with the way out of it.
func (a *app) issueListProblem(message string) {
	switch {
	case a.issues.unsupported:
		issueEmpty(issueIcon, s.Palette.TextMuted, tr("No issue tracker here"),
			tr("Issues are read from GitHub, GitLab and Gitea / Forgejo. Bitbucket and Gerrit have none."), a.hideIssuesButton)
	case a.hostingNotApplied():
		issueEmpty(settingsIcon, s.Palette.TextMuted, tr("Git hosting is turned off"),
			tr("Select a Git hosting configuration for this repository to see its issues."),
			func() {
				a.hideIssuesButton()
				navPrimaryButton(tr("Add")).OnClick(handler(a.openHostingAccess))
			})
	default:
		issueEmpty(warningIcon, s.Palette.Warning, tr("Could not load issues"), message, func() {
			navButton(tr("Git setup")).OnClick(handler(a.openHostingAccess))
			navPrimaryButton(tr("Retry")).OnClick(handler(a.refreshIssues))
			a.hideIssuesButton()
		})
	}
}

// issueEmpty is a page with nothing to list: a glyph, as on the requests page,
// what that means, and what to do about it.
func issueEmpty(icon *ui.SVG, color s.Color, title, hint string, actions func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(26), s.TextColor(color))
		ui.Text(title).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 2) }))
		ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(360))
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.Padding(6, 0, 0), s.Wrap(true), s.Justify(s.Center)).Children(actions)
		}
	})
}

func (a *app) issueStateTabRow() {
	selected := bindFunc(func() int { return a.issues.filter }, func(v int) {
		a.issues.filter = v
		a.chooseIssueFilter()
	})
	stateTabRow(tr("Issue state"), selected, len(issueStateTabs), func(i int) string {
		return a.issueTabLabel(issueStateTabs[i].filter, tr(issueStateTabs[i].label))
	})
}

// issueRow is one listed issue: its state, title, number, author, age and
// labels, and who is on it.
func (a *app) issueRow(issue forge.Issue, row ui.ListRow) {
	services := currentServices()
	muted := s.TextColor(s.Palette.TextMuted)
	label, color, icon := issueStateLook(issue.State)
	line := hostingRow(row, icon, color, label, func() {
		ui.Text(issue.Title).Style(s.FontWeight(s.Bold), s.MaxLines(2)).Tooltip(issue.Title)
		ui.Row().Style(s.Gap(7), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				ui.Text(fmt.Sprintf("#%d", issue.Number)).Style(s.SingleLine(true), s.NoShrink(true), muted, smallText(1))
				rowWho(issue.Author, func() string { return issueAge(issue) },
					stateTimes(issue.State, issue.CreatedAt, issue.ClosedAt, issue.UpdatedAt))
			})
			if issue.Comments > 0 {
				ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Icon(issueCommentIcon).Style(s.FontSize(12), muted)
					ui.Text(strconv.Itoa(issue.Comments)).Style(muted, smallText(1))
				})
			}
			rowLabels(issue.Labels, issue.LabelStyles)
		})
	}, func() {
		if len(issue.Assignees) == 0 {
			return
		}
		ui.Row().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
			for _, person := range issue.Assignees[:min(3, len(issue.Assignees))] {
				ui.Row().Style(s.NoShrink(true)).Tooltip("@" + person.Username).Children(func() {
					a.personAvatar(person.Username, person.Avatar)
				})
			}
		})
	})
	choose := handler(func() { a.chooseIssueRow(row.Index()) })
	line.ObserveInput(a.rightClickChooses(choose))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		canBrowse := issue.URL != "" && a.openExternalURL != nil
		m.Item(tr("Open in browser")).Disabled(!canBrowse).OnClick(handler(func() { a.openExternalURL(issue.URL) }))
		m.Separator()
		m.Item(tr("Copy link")).Disabled(issue.URL == "").OnClick(handler(func() { a.notifyCopied(services, "issue link", issue.URL) }))
		m.Item(tr("Copy title")).OnClick(handler(func() { a.notifyCopied(services, "issue title", issue.Title) }))
	}))
}
