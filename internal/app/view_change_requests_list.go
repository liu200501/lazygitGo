package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const requestPartChecks = "checks"

const (
	requestPartDescription = "description"
	requestPartDiscussions = "discussions"
	requestPartActivity    = "activity"
	requestPartCommits     = "commits"
	requestPartChanges     = "changes"
	requestPartSidebar     = "sidebar"
)

var requestParts = []struct{ id, label string }{
	{requestPartDescription, "Description"},
	{requestPartDiscussions, "Discussions"},
	{requestPartActivity, "System activity"},
	{requestPartCommits, "Commits"},
	{requestPartChanges, "Changed files"},
	{requestPartSidebar, "People and labels"},
}

func (a *app) requestPartVisible(id string) bool {
	return !slices.Contains(a.settings.HiddenRequestParts, id)
}

func (a *app) setRequestPartVisible(id string, visible bool) {
	hidden := slices.DeleteFunc(slices.Clone(a.settings.HiddenRequestParts), func(part string) bool { return part == id })
	if !visible {
		hidden = append(hidden, id)
	}
	a.settings.HiddenRequestParts = hidden
	a.saveSettings()
}

// openRequestLink opens a link written in a request's Markdown. Relative links
// (uploads, "/group/project/-/issues/3") resolve against the request's server.
func (a *app) requestHostingAccount() (hostingAccount, bool) {
	if account, bound := a.boundHostingAccount(); bound {
		return account, true
	}
	item, ok := a.selectedChangeRequest()
	if !ok {
		return hostingAccount{}, false
	}
	host := hostingHostname(item.URL)
	var matched *hostingAccount
	for index := range a.settings.HostingAccounts {
		account := &a.settings.HostingAccounts[index]
		if hostingHostname(account.URL) == host || slices.Contains(account.Aliases, host) {
			if matched != nil {
				return hostingAccount{}, false
			}
			matched = account
		}
	}
	if matched != nil {
		return *matched, true
	}
	return hostingAccount{}, false
}

// changeRequestToolbarURLs falls back to the repository address when the list
// has no request URLs, such as a project with no open requests.
func (a *app) changeRequestToolbarURLs() (create, issues string) {
	issues = a.requestIssuesURL()
	if a.hostingNotApplied() {
		// The issues may be elsewhere than the Git host.
		return "", issues
	}
	create = a.changeRequests.newURL
	if create != "" && issues != "" {
		return create, issues
	}
	provider, project := a.changeRequestRemoteProject()
	if create == "" {
		create = defaultNewChangeRequestURL(provider, project)
	}
	return create, issues
}

// defaultNewChangeRequestURL is the page that starts a request in a project
// whose list gave no request address to work from.
func defaultNewChangeRequestURL(provider, project string) string {
	if project == "" {
		return ""
	}
	switch provider {
	case hostingProviderGitHub, hostingProviderGitea:
		return project + "/compare"
	case hostingProviderGitLab:
		return project + "/-/merge_requests/new"
	case hostingProviderBitbucket:
		return bitbucketNewRequestURL(project)
	}
	return ""
}

// requestTitle shows a request's title with each issue in it a link, as in its
// description.
func (a *app) requestTitle(title string) ui.Element {
	issues := a.issueRules().find(title)
	if len(issues) == 0 {
		return ui.Text(title)
	}
	return ui.RichText(func() {
		done := 0
		for _, issue := range issues {
			ui.Text(title[done:issue.from])
			ui.Link(title[issue.from:issue.to], "").Tooltip(issue.address).OnClick(handler(func() { a.openRequestLink(issue.address) }))
			done = issue.to
		}
		ui.Text(title[done:])
	})
}

func (a *app) openRequestLink(link string) { a.openHostedLink(a.chosenRequestURL(), link) }

// openHostedLink opens a link written in the request or the issue at page.
func (a *app) openHostedLink(page, link string) {
	link = strings.TrimSpace(link)
	// A file still on its way up has no address yet.
	if a.openExternalURL == nil || strings.HasPrefix(link, "#") || strings.HasPrefix(link, draftFilePrefix) {
		return
	}
	if resolved := hostedLink(page, link); ui.SafeToOpen(resolved) {
		if number, ok := a.hostIssueNumber(resolved); ok && a.sectionVisible(sectionIssues) {
			a.openIssueHere(number, resolved)
			return
		}
		a.openExternalURL(resolved)
	}
}

// markdownLinks opens the links of a Markdown view that shows a text of the
// request or the issue at page.
func (a *app) markdownLinks(page string) func(string) bool {
	return safeEventBool(func(link string) bool {
		a.openHostedLink(page, link)
		return true
	})
}

func (a *app) requestMarkdown(text string) { a.hostingMarkdown(text, a.requestMarkdownOptions) }

// chosenRequestURL is the address of the request being read, or none.
func (a *app) chosenRequestURL() string {
	item, _ := a.selectedChangeRequest()
	return item.URL
}

// requestMarkdownOptions are the chosen request's, with its pictures.
func (a *app) requestMarkdownOptions() *hostedReading {
	cr := &a.changeRequests
	page := ""
	if item, ok := a.selectedChangeRequest(); ok {
		page = item.URL
	}
	if cr.md == nil || cr.mdPage != page || cr.mdDetail != cr.detail {
		var signed map[string]string
		if cr.detail != nil {
			signed = cr.detail.Images
		}
		images := a.commentImages(a.changeRequestWorkContext(), page, signed)
		cr.mdDetail = cr.detail
		cr.md, cr.mdPage = &hostedReading{onLink: a.markdownLinks(page), loadImage: images.load}, page
	}
	return cr.md
}

func requestStateLabel(item forge.ChangeRequest) string {
	switch item.State {
	case forge.StateMerged:
		return tr("Merged")
	case forge.StateClosed:
		return tr("Closed")
	}
	if currentLanguage != defaultLanguage {
		return tr("Open change request status")
	}
	return tr("Open")
}

func (a *app) changeRequestsView() {
	// Known by the time a comment box shows, which would else be made twice.
	a.uploads()
	a.collapsibleContentPaneSplit(a.requestsListWidth(), &a.workspacePaneCollapsed[sectionPullRequests],
		"Expand list pane", a.changeRequestListPane, a.changeRequestDetailPane)
}

func (a *app) changeRequestListPane() {
	cr := &a.changeRequests
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(pullRequestIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(live(func() string { return tr(a.sectionLabel(sectionPullRequests)) })).Style(s.FontWeight(s.Bold))
			// The tabs give the totals once those are known.
			ui.Show(liveBool(func() bool {
				_, known := cr.counts[changeRequestFilters[cr.filter].filter]
				return len(cr.items) > 0 && !known
			}), func() {
				changeRequestCountBadge(func() (int, bool) { return len(cr.items), cr.more })
			})
			issues := func() string { _, issues := a.changeRequestToolbarURLs(); return issues }
			jjCreate := buttonAction("New pull request", "Open the page that creates a pull or merge request", plusIcon, 14, 3, 2,
				func() bool { return a.actionBusy || a.openExternalURL == nil }, a.openJJRequestForm)
			jjCreate.show = a.jjMode
			create := buttonAction("New pull request", "Open a pull or merge request for the current branch", plusIcon, 14, 3, 2,
				nil, a.openNewRequest)
			create.show = a.requestCreateInApp
			// Gerrit has no page to create a change on: a push makes it.
			reviewPush := buttonAction("Push for review", "Push the new commits to Gerrit as changes", pushIcon, 14, 3, 2,
				func() bool { return a.actionBusy }, a.openReviewPush)
			reviewPush.show = a.canPushForReview
			openIssues := a.requestPageAction("Issues", "Open this project's issues in your browser", issueIcon, 3, issues)
			openIssues.show = func() bool { return issues() != "" }
			openIssues.button = func() {
				a.requestPageButton("Issues", "Open this project's issues in your browser", issueIcon, issues).
					Tooltip(live(func() string {
						if tracker, _ := a.requestIssuesPage(); tracker != "" {
							return trf("Open %s in your browser", tracker)
						}
						return tr("Open this project's issues in your browser")
					}))
			}
			headerActions([]headerAction{
				refreshAction(listRefresh{label: "Refresh pull requests", tooltip: "Reload pull and merge requests from the server",
					busy: func() bool { return cr.loading }, run: a.refreshChangeRequests}, 1),
				jjCreate,
				create,
				reviewPush,
				openIssues,
				buttonAction("Pull request inbox", "Open requests from all your repositories", inboxIcon, 14, 3, 3, nil, a.openRequestInbox),
				buttonAction("Connect host", "Set the server address and access token", settingsIcon, 14, 3, 4, nil, a.openHostingAccess),
				filterAction("Filter by author, branch, label or date",
					func() bool { return len(cr.filters.parts()) > 0 }, a.openChangeRequestFilters),
			}, nil, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionPullRequests], "Collapse list pane") })
		})
		a.hostedProjectLine()
		a.readOnlyLine(func() string {
			if !cr.loaded || cr.err != "" {
				return ""
			}
			return cr.readOnlyReason()
		})
		a.changeRequestStateTabs()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// Emptying the box (backspace or the clear button) drops the
			// search at once, without waiting for Enter.
			query := bindFunc(func() string { return cr.search }, func(v string) {
				cr.search = v
				if strings.TrimSpace(v) == "" && cr.searchApplied != "" {
					a.chooseChangeRequestFilter()
				}
			})
			input := searchField(query).
				Placeholder(tr("Search title, description or @author")).
				OnSubmit(handler(a.searchChangeRequests))
			recordedField(input.Element).Label(tr("Search pull requests")).Style(s.Grow(1))
			iconButton("Recent searches", "Show your recent searches", historyIcon, nil, a.openRequestSearches)
		})
		filterBadgeRow(func() []string { return cr.filters.parts() }, func() {
			clearFilterButton("Clear all filters", a.clearChangeRequestFilters)
		})
		a.requestSearchBadges()
		ui.DynamicOn(live(a.changeRequestListState), func(state requestListState) {
			a.changeRequestListBody(state)
		})
	})
}

// requestPageButton opens a page of the hosting site, and rests while the
// repository gives no address for it.
func (a *app) requestPageButton(label, tooltip string, icon *ui.SVG, address func() string) ui.Element {
	return flatIconButton(label, tooltip, icon, 14, 3,
		func() bool { return address() == "" || a.openExternalURL == nil },
		func() {
			if target := address(); target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		})
}

func (a *app) requestPageAction(label, tooltip string, icon *ui.SVG, rank int, address func() string) headerAction {
	return headerAction{
		rank:   rank,
		button: func() { a.requestPageButton(label, tooltip, icon, address) },
		menu: menuAction(label, func() bool { return address() == "" || a.openExternalURL == nil }, func() {
			if target := address(); target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		}),
		icon: icon,
	}
}

// changeRequestStateTabs is the row of state tabs, each with its number once
// known.
func (a *app) changeRequestStateTabs() {
	selected := bindFunc(func() int { return a.changeRequests.filter }, func(v int) {
		a.changeRequests.filter = v
		a.chooseChangeRequestFilter()
	})
	stateTabRow(tr("Request state"), selected, len(changeRequestFilters), func(i int) string {
		return a.changeRequestTabLabel(changeRequestFilters[i].filter, tr(changeRequestFilters[i].label))
	})
}

// requestListState says which of its faces the list pane shows.
type requestListState struct {
	kind       int // requestListLoading and below
	title      string
	remedy     string // what to do about the failure, where that is known
	said       string // the server's or the tool's own words
	notApplied bool
}

const (
	requestListLoading = iota
	requestListFailed
	requestListEmpty
	requestListShown
)

func (a *app) changeRequestListState() requestListState {
	cr := &a.changeRequests
	switch {
	case cr.loading && len(cr.items) == 0:
		return requestListState{kind: requestListLoading}
	case cr.err != "":
		return requestListState{kind: requestListFailed, title: cr.errorTitle, remedy: cr.errRemedy, said: cr.err, notApplied: a.hostingNotApplied()}
	case cr.loaded && len(cr.items) == 0:
		return requestListState{kind: requestListEmpty}
	}
	return requestListState{kind: requestListShown}
}

func (a *app) changeRequestListBody(state requestListState) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	switch state.kind {
	case requestListLoading:
		loadingPane("Fetching", "Fetching…")
		return
	case requestListFailed:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
			title := state.title
			guidance := "Check your Git setup, then click Refresh to try again."
			buttonLabel := "Git setup"
			said := state.said
			if state.remedy != "" {
				guidance = state.remedy
				_, said, _ = strings.Cut(said, "\n\n")
			}
			if state.notApplied {
				title, said = "Git hosting is turned off", ""
				guidance = "Select a Git hosting configuration for this repository to see its pull requests."
				buttonLabel = "Set up configuration"
			}
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
			ui.Text(tr(guidance)).Style(muted, s.TextAlign(s.Center))
			if said != "" {
				ui.Text(said).Selectable().Style(muted, smallText(1), s.TextAlign(s.Center), s.MaxLines(6), s.Ellipsis("…"))
			}
			navButton(tr(buttonLabel)).OnClick(handler(a.openHostingAccess))
		})
		return
	case requestListEmpty:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			// A green tick says the host answered, in place of the word "Connected".
			ui.Icon(checkCircleIcon).Style(s.FontSize(26), s.TextColor(s.Palette.Success)).Label(tr("Connected")).Tooltip(tr("Connected"))
			ui.Text(live(func() string {
				if changeRequestFilters[cr.filter].filter == forge.FilterOpen &&
					cr.searchApplied == "" && cr.filters.active() == 0 {
					return tr(a.requestWord("No open pull requests", "No open merge requests"))
				}
				return tr(a.requestWord("No matching pull requests", "No matching merge requests"))
			})).Style(muted, s.TextAlign(s.Center))
			a.otherHostedProjects()
		})
		skippedEntriesNote(func() []int { return cr.skipped })
		return
	}
	cr.list.LoadMore, cr.list.MayLoad = a.loadMoreChangeRequests, a.mayLoadMoreChangeRequests
	cr.list.Chosen = func(int) { a.loadSelectedChangeRequestDetail(false) }
	a.keyboardList(&cr.list, func() []forge.ChangeRequest { return cr.items }, changeRequestKey, a.changeRequestRow).
		Style(s.Grow(1), s.MinHeight(0), s.Gap(hostingRowGap))
	hostingListFoot(func() bool { return cr.loadingMore }, &cr.moreErr, a.loadMoreChangeRequests)
	skippedEntriesNote(func() []int { return cr.skipped })
}

// hostingListFoot says under a list that more of it is being read, or why that
// failed.
func hostingListFoot(loading func() bool, problem *string, again func()) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Show(liveBool(loading), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Fetching"))
			ui.Text(tr("Fetching…")).Style(muted)
		})
	}, func() {
		ui.Show(liveBool(func() bool { return *problem != "" }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				message := live(func() string { return *problem })
				ui.Text(message).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1)).Tooltip(message)
				navButton(tr("Retry")).OnClick(handler(func() {
					*problem = ""
					again()
				}))
			})
		})
	})
}

// skippedEntriesNote says under a list that some of it is missing, as what the
// server sent for those entries could not be read.
func skippedEntriesNote(skipped func() []int) {
	ui.Show(liveBool(func() bool { return len(skipped()) > 0 }), func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 2)).Children(func() {
			ui.Icon(warningIcon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(s.Palette.Warning))
			ui.Text(live(func() string { return skippedEntriesText(skipped()) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Shrink(1), s.MinWidth(0)).
				Tooltip(tr("The server sent them in a form this version does not know. The others are all here."))
		})
	})
}

// skippedNumbersShown is how many of the entries left out are named.
const skippedNumbersShown = 5

func skippedCountText(count int) string {
	if count == 1 {
		return tr("1 entry could not be read and is left out")
	}
	return trf("%d entries could not be read and are left out", count)
}

func skippedEntriesText(skipped []int) string {
	text := skippedCountText(len(skipped))
	var names []string
	for _, number := range skipped {
		if number > 0 && len(names) < skippedNumbersShown {
			names = append(names, "#"+strconv.Itoa(number))
		}
	}
	if len(names) == 0 {
		return text
	}
	if len(names) < len(skipped) {
		names = append(names, "…")
	}
	return text + " (" + strings.Join(names, ", ") + ")"
}

// changeRequestRow is one listed request: its title, then its number, author,
// age and branch in quiet type. A third line is there only for an unusual
// target branch, what the reviewers said and labels.
func (a *app) changeRequestRow(item forge.ChangeRequest, row ui.ListRow) {
	services := currentServices()
	muted := s.TextColor(s.Palette.TextMuted)
	icon, color, state := a.requestRowLook(item)
	line := hostingRow(row, icon, color, state, func() {
		title := ui.Text(requestListTitle(item)).Style(s.FontWeight(s.Bold), s.MaxLines(2)).Tooltip(item.Title)
		if item.Draft && item.State == forge.StateOpen {
			title.Style(muted)
		}
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			a.requestNumberLink(item)
			rowWho(item.Author, func() string { return requestAge(item) },
				stateTimes(item.State, item.CreatedAt, item.EndedAt, item.UpdatedAt))
			// A Gerrit change has no source branch, only the one it targets.
			if item.SourceBranch != "" {
				ui.Icon(branchIcon).Style(s.FontSize(11), s.NoShrink(true), muted)
				ui.Text(middleEllipsis(item.SourceBranch, 26)).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), muted, smallText(1)).
					Tooltip(item.SourceBranch + " → " + item.TargetBranch)
			}
		})
		verdict, tint := requestVerdict(item)
		// The usual target goes without saying; a release branch shows.
		unusual := item.TargetBranch != "" && !isDefaultBranchName(item.TargetBranch)
		if !unusual && verdict == "" && len(item.Labels) == 0 {
			return
		}
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if unusual {
				ui.Row().Style(s.MaxWidth(s.Percent(100)), s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text("→").Style(muted, smallText(2))
					a.requestRowChip(middleEllipsis(item.TargetBranch, 32), func() s.Color { return s.Palette.Accent })
				})
			}
			if verdict != "" {
				ui.Text(tr(verdict)).Style(s.SingleLine(true), smallText(1), s.TextColor(tint))
			}
			rowLabels(item.Labels, item.LabelStyles)
		})
	}, func() {
		if item.Author != "" {
			ui.Row().Style(s.NoShrink(true)).Tooltip("@" + item.Author).Children(func() {
				a.personAvatar(item.Author, item.AuthorAvatar)
			})
		}
	})
	choose := handler(func() { a.chooseChangeRequestRow(row.Index()) })
	line.ObserveInput(a.rightClickChooses(choose))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) { a.changeRequestRowMenu(m, row.Index(), services) }))
}

// requestRowLook is the glyph, color and name of a listed request's state.
func (a *app) requestRowLook(item forge.ChangeRequest) (*ui.SVG, s.Color, string) {
	switch {
	case item.State == forge.StateMerged || item.State == forge.StateClosed:
		return requestStateIcon(item.State), a.requestStateColor(item.State), requestStateLabel(item)
	case item.Draft:
		return requestDraftIcon, s.Palette.TextMuted, tr("Draft")
	}
	return pullRequestIcon, a.requestStateColor(item.State), requestStateLabel(item)
}

// requestVerdict is what reviewers said of an open request, or "". GitLab's
// listing gives whether it can merge in that place, which is no verdict.
func requestVerdict(item forge.ChangeRequest) (string, s.Color) {
	if item.State != forge.StateOpen {
		return "", s.Palette.TextMuted
	}
	switch said := strings.ToLower(item.ReviewDecision); {
	case said == "approved":
		return "Approved", s.Palette.Success
	case said == "changes requested", said == "requested changes":
		return "Changes requested", s.Palette.Warning
	case item.Provider == forge.Gerrit:
		return item.ReviewDecision, s.Palette.TextMuted
	}
	return "", s.Palette.TextMuted
}

// requestHeaderSignature is what of the chosen request its header shows; the
// header is made again when it changes.
type requestHeaderSignature struct {
	issues                                                              issueRules
	key, title, labels, source, target, author, avatar, url, sourceRepo string
	state                                                               forge.State
	draft, crossRepo                                                    bool
	updated                                                             int64
	detail                                                              *forge.Detail
	standing                                                            *forge.Standing
	standingErr                                                         string
	readOnly, reading, cardAway                                         bool
}

// requestCardAway says the page on screen is not the Overview, where the merge
// card stands, so the header says in a few words what the card would.
func (a *app) requestCardAway() bool {
	return a.changeRequests.detail != nil && a.changeRequests.tab > 0
}

func (a *app) requestHeaderFace() requestHeaderSignature {
	item, _ := a.selectedChangeRequest()
	return requestHeaderSignature{
		key: changeRequestKey(item), title: item.Title, labels: strings.Join(item.Labels, "\x00"),
		source: item.SourceBranch, target: item.TargetBranch, author: item.Author, avatar: item.AuthorAvatar,
		url: item.URL, sourceRepo: item.SourceRepoURL, issues: a.issueRules(), state: item.State,
		draft: item.Draft, crossRepo: item.CrossRepo, updated: item.UpdatedAt.UnixNano(),
		detail: a.changeRequests.detail, standing: a.changeRequests.standing, standingErr: a.changeRequests.standingErr,
		readOnly: a.requestReadOnly(), reading: a.requestCardReading(),
		cardAway: a.requestCardAway(),
	}
}

type requestBodySignature struct {
	key, err, hidden string
	issues           issueRules
	loading          bool
	detail           *forge.Detail
	readOnly         string // the comment box gives way to it
}

func (a *app) changeRequestDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() bool { _, ok := a.selectedChangeRequest(); return ok }), func(ok bool) {
			if !ok {
				a.emptyRegion("empty-change-request", tr("Select a pull or merge request"),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					ui.Icon(pullRequestIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Select a pull or merge request")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			header := func() {
				ui.DynamicOn(live(a.requestHeaderFace), func(requestHeaderSignature) {
					if item, ok := a.selectedChangeRequest(); ok {
						a.changeRequestHeader(item)
					}
				})
			}
			hostingPane(lazyScroll(&a.changeRequests.paneScroll), a.requestPageFlows, header, a.changeRequestBody)
		})
	})
}

// requestPageFlows says the request's page is as tall as its content: the
// changes fill the pane instead, as do the notes that stand for a page.
func (a *app) requestPageFlows() bool {
	cr := &a.changeRequests
	if cr.detail == nil || cr.detailLoading || cr.detailErr != "" {
		return false
	}
	tabs := a.requestTabs(*cr.detail)
	return tabs[min(max(cr.tab, 0), len(tabs)-1)].id != requestPartChanges
}

func (a *app) changeRequestBody() {
	ui.DynamicOn(live(func() requestBodySignature {
		item, _ := a.selectedChangeRequest()
		cr := &a.changeRequests
		return requestBodySignature{
			key: changeRequestKey(item), err: cr.detailErr, loading: cr.detailLoading, detail: cr.detail,
			hidden: strings.Join(a.settings.HiddenRequestParts, ","), issues: a.issueRules(),
			readOnly: cr.readOnlyReason(),
		}
	}), func(body requestBodySignature) {
		switch {
		case body.loading:
			loadingPane("Loading request details", "Reading files, commits and discussions.")
		case body.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Text(body.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				navButton(tr("Retry")).OnClick(handler(func() { a.loadSelectedChangeRequestDetail(true) }))
			})
		case body.detail != nil:
			a.changeRequestTabs(*body.detail)
		}
	})
}

func changeRequestCountBadge(state func() (count int, more bool)) {
	pillBadge(live(func() string {
		count, _ := state()
		return strconv.Itoa(count)
	})).Tooltip(live(func() string { return changeRequestCountTooltip(state()) }))
}

func changeRequestCountTooltip(count int, more bool) string {
	tooltip := trf("%d pull or merge requests shown.", count)
	if more {
		tooltip = trf("%d pull or merge requests loaded so far. Scroll down to load more.", count)
	}
	return tooltip
}

// changeRequestHeader follows GitLab's own page: kind and number, a wrapping
// title, a row of status badges, then who, from where, and when.
func (a *app) changeRequestHeader(item forge.ChangeRequest) {
	muted := s.TextColor(s.Palette.TextMuted)
	// Where the page is narrow the buttons go below the title, which would
	// otherwise break every few letters.
	ui.Row().Style(s.Wrap(true), s.Align(s.Start), s.Gap(4)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(260), s.MinWidth(0), s.Gap(4)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number),
				tr("Open this request in your browser"), item.URL)
			a.requestTitle(item.Title).Selectable().Style(s.FontSize(hostingTitleSize), s.FontWeight(s.Bold))
		})
		ui.Row().Style(s.Wrap(true), s.MaxWidth(s.Percent(100)), s.Gap(4)).Children(func() { a.requestHeaderButtons(item) })
	})
	// As tall as the Merge button that joins it away from the Overview, so the
	// tabs below stay where they are from one page to the next.
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center), s.MinHeight(iconButtonHeight)).Children(func() {
		a.requestStatePill(item)
		if item.Draft {
			pill(tr("Draft"), s.Palette.TextMuted, requestDraftIcon)
		}
		// The panel beside the page lists the labels.
		if !a.requestPartVisible(requestPartSidebar) {
			for _, label := range item.Labels {
				a.requestLabel(label)
			}
		}
		if item.Provider == forge.Gerrit {
			if detail := a.changeRequests.detail; detail != nil {
				if detail.PatchSet > 0 {
					pill(trf("Patch set %d", detail.PatchSet), s.Palette.TextMuted, nil)
				}
				if detail.ChangeID != "" {
					ui.Text(detail.ChangeID).Selectable().Style(muted, smallText(1)).Tooltip(tr("Gerrit Change-Id"))
				}
			}
		}
		if a.requestCardAway() {
			a.compactMergeStatus(item)
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if item.Author != "" {
			a.personAvatar(item.Author, item.AuthorAvatar)
			ui.Text(item.Author).Style(s.FontWeight(s.Bold))
		}
		if item.Provider == forge.Gerrit {
			ui.Text(tr("proposed this change on branch")).Style(muted)
			a.branchChip(item, item.TargetBranch, false)
		} else {
			ui.Text(tr("requested to merge")).Style(muted)
			a.branchChip(item, item.SourceBranch, true)
			ui.Text(tr("into")).Style(muted)
			a.branchChip(item, item.TargetBranch, false)
		}
		if age := requestAge(item); age != "" {
			ui.Text(live(func() string { return requestAge(item) })).Style(muted).
				Tooltip(stateTimes(item.State, item.CreatedAt, item.EndedAt, item.UpdatedAt))
		}
		ui.DynamicOn(live(func() string { return a.requestPlace(item) }), func(place string) {
			if place != "" {
				pill(place, s.Palette.TextMuted, branchIcon)
			}
		})
	})
	// With the page read, the card stands in it, after the description.
	if a.changeRequests.detail == nil && !a.changeRequests.detailLoading {
		a.changeRequestCard(item)
	}
}

func (a *app) requestHeaderButtons(item forge.ChangeRequest) {
	ui.Show(liveBool(a.canEditRequest), func() {
		flatIconButton("Edit request", "Change the title, the description or the target branch", editIcon, 15, 4,
			func() bool { return a.changeRequests.mutationBusy }, a.openRequestEditor)
	})
	ui.Show(liveBool(func() bool { return a.canReachRequestCode(item) }), func() {
		services := currentServices()
		code := quietButton(4).Label(tr("Use this request's code")).Tooltip(tr("Check it out, compare it or find its branch in this repository"))
		code.Style(wideButtonSize())
		code.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
				ui.Icon(branchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Text))
				ui.Icon(chevronDownIcon).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
		})
		code.PopoverMenuButton(safeEvent(func(m *ui.Menu) { a.requestCodeMenu(m, item, services, false) }))
	})
	ui.Show(liveBool(func() bool { return a.canOpenRequestWorktree(item) }), func() {
		iconTextButtonState("Open in new worktree", "Fetch this request's code into a folder of its own; your work here stays as it is", worktreesIcon, false,
			func() bool { return a.actionBusy }, func() { a.openRequestWorktree(item) }).Style(s.NoShrink(true))
	})
	flatIconButton("Open in browser", "Open this request on "+changeRequestProviderName(item.Provider), externalLinkIcon, 15, 4,
		func() bool { return item.URL == "" || a.openExternalURL == nil }, func() { a.openExternalURL(item.URL) })
	flatIconButton("Refresh request details", "Reload files, commits and discussions", refreshIcon, 15, 4,
		func() bool { return a.changeRequests.detailLoading || a.changeRequests.detailRereading },
		func() { a.loadSelectedChangeRequestDetail(true) })
	a.markdownSourceButton()
	flatIconButton("Display options", "Choose which parts to show", settingsIcon, 15, 4,
		nil, func() { a.changeRequests.showDisplay = !a.changeRequests.showDisplay })
}

// requestNeedsUpdate reports whether the provider says the source branch has
// to catch up with its target: it conflicts, or it has fallen behind.
func requestNeedsUpdate(status string) (conflicts, needs bool) {
	lower := strings.ToLower(status)
	switch {
	case strings.Contains(lower, "conflict"), lower == "dirty":
		return true, true
	case strings.Contains(lower, "need rebase"), lower == "behind":
		return false, true
	}
	return false, false
}

// requestHasUpdateNotice says the update line shows under the request.
func (a *app) requestHasUpdateNotice(item forge.ChangeRequest) bool {
	detail := a.changeRequests.detail
	if detail == nil || item.State != forge.StateOpen || item.CrossRepo || item.SourceBranch == "" || item.TargetBranch == "" {
		return false
	}
	_, needs := requestNeedsUpdate(detail.MergeStatus)
	return needs
}

func (a *app) changeRequestDisplayOptions() {
	closeModal := func() { a.changeRequests.showDisplay = false }
	modalOverlay(func() bool { return a.changeRequests.showDisplay }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Display options")).
				Style(s.Width(380), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12),
					s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(settingsIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Display options")).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(tr("Choose which parts to show")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close", "Escape", closeIcon, nil, closeModal)
				})
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0)).Children(func() {
					for _, part := range requestParts {
						visible := bindFunc(func() bool { return a.requestPartVisible(part.id) },
							func(v bool) { a.setRequestPartVisible(part.id, v) })
						recordedInput(ui.Checkbox(visible, tr(part.label)))
					}
				})
				ui.Row().Style(s.Justify(s.End)).Children(func() {
					confirmTextButton("Done", "Close", false, nil, closeModal)
				})
			})
		})
	})
}

type requestTab struct {
	id    string
	label string
	count int
}

// requestTabs are the pages of a request, each with a count. Parts the user
// turned off are left out.
func (a *app) requestTabs(detail forge.Detail) []requestTab {
	tabs := []requestTab{{id: "overview", label: tr("Overview"), count: userDiscussionCount(detail.Discussions)}}
	if a.requestPartVisible(requestPartCommits) {
		tabs = append(tabs, requestTab{id: requestPartCommits, label: tr("Commits"), count: len(detail.Commits)})
	}
	if a.requestPartVisible(requestPartChanges) {
		tabs = append(tabs, requestTab{id: requestPartChanges, label: tr("Changes"), count: len(detail.Files)})
	}
	if len(detail.Checks) > 0 {
		tabs = append(tabs, requestTab{id: requestPartChecks, label: tr("Checks"), count: len(detail.Checks)})
	}
	return tabs
}

// changeRequestTabs is GitLab's Overview / Commits / Changes strip.
func (a *app) changeRequestTabs(detail forge.Detail) {
	tabs := a.requestTabs(detail)
	if a.changeRequests.tab >= len(tabs) {
		a.changeRequests.tab = 0
	}
	chosen := func() int { return min(max(a.changeRequests.tab, 0), len(tabs)-1) }
	strip := ui.TabsBase(bind(&a.changeRequests.tab))
	recordedInput(strip.List)
	strip.List.Style(s.Direction(s.Horizontal), s.Gap(2), s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true))
	strip.List.Children(func() {
		for i, tab := range tabs {
			element := strip.Tab().Label(tab.label).Style(s.Padding(0, 12), cornerRadius(0))
			element.Children(func() {
				ui.Column().Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
						ui.Text(tab.label).Style(restyled(func(*ui.Theme) s.Attr {
							if i == chosen() {
								return s.FontWeight(s.Bold)
							}
							return s.TextColor(s.Palette.TextMuted)
						}))
						if tab.count > 0 {
							pillBadge(strconv.Itoa(tab.count))
						}
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(2), restyled(func(*ui.Theme) s.Attr {
						if i == chosen() {
							return s.Background(s.Palette.Accent)
						}
						return s.Attr{}
					}))
				})
			})
		}
	})
	ui.Divider()
	pageProblem(func() string { return a.changeRequests.mutationErr })
	pageProblem(a.unreadPartsText)
	a.issueSuggestion()
	newContentNotice(func() bool { return a.changeRequests.news != nil }, "There is new activity on this request", func() {
		if news := a.changeRequests.news; news != nil {
			a.showRequestNews(*news)
		}
	})
	type shown struct {
		id      string
		diffMax bool
	}
	ui.DynamicOn(live(func() shown {
		id := tabs[chosen()].id
		return shown{id, id == requestPartChanges && a.changeRequests.diffMax}
	}), func(page shown) {
		if page.id == requestPartChanges {
			if page.diffMax {
				// One diff state is drawn at a time: the full-window view has it now.
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(tr("The changes are open in the drawer.")).Style(s.TextColor(s.Palette.TextMuted))
					navButton(tr("Close the changes")).OnClick(handler(func() { a.changeRequests.diffMax = false }))
				})
				return
			}
			a.changeRequestFiles(detail, false)
			return
		}
		// The place is kept while the same page is read again, as after a
		// comment, and starts at the top for another one.
		scroll := lazyScroll(&a.changeRequests.pageScroll)
		if item, ok := a.selectedChangeRequest(); ok {
			if at := changeRequestKey(item) + "\x00" + page.id; at != a.changeRequests.pageScrollFor {
				a.changeRequests.pageScrollFor = at
				scrollToTop(scroll)
				scrollToTop(a.changeRequests.paneScroll)
			}
		}
		hostingScroll(scroll).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 0, 12)).Children(func() {
				switch page.id {
				case requestPartCommits:
					a.changeRequestCommits(detail)
				case requestPartChecks:
					a.changeRequestChecks(detail)
				default:
					var panel func()
					if a.requestPartVisible(requestPartSidebar) {
						panel = func() { a.changeRequestSidebar(detail) }
					}
					conversationPage(func() { a.changeRequestOverview(detail) }, panel)
				}
			})
		})
	})
}

// changeRequestOverview is the conversation, as the Issues page has it: the
// description, whether the request can be merged, what was said and done since,
// and the box for the next comment.
func (a *app) changeRequestOverview(detail forge.Detail) {
	item, _ := a.selectedChangeRequest()
	writable := !a.requestReadOnly()
	hint := a.requestAccessHint(item)
	// The conversation ends with the comment box, or with why there is none.
	ended := !writable && hint == ""
	var entries []forge.Discussion
	if a.requestPartVisible(requestPartDiscussions) {
		entries = a.requestActivityEntries(detail)
	}
	described := a.requestPartVisible(requestPartDescription)
	if described {
		said := tr("Description")
		if !item.CreatedAt.IsZero() {
			said = saidAgo("opened %s", item.CreatedAt)
		}
		a.timelineComment(timelineCard{
			author: item.Author, avatar: item.AuthorAvatar, said: said, when: item.CreatedAt, mine: func() bool { return a.requestCommentMine(item.Author) },
			first: true, last: len(entries) == 0 && ended,
			badges: func() {
				pill(tr("Author"), s.Palette.TextMuted, nil)
				ui.Show(liveBool(a.canEditRequest), func() {
					iconButton("Edit description", "Edit description", editIcon,
						func() bool { return a.changeRequests.mutationBusy }, a.openRequestEditor)
				})
			},
			body: func() {
				timelineBody(func() {
					if strings.TrimSpace(detail.Description) == "" {
						ui.Text(tr("No description provided")).Style(s.TextColor(s.Palette.TextMuted))
						return
					}
					a.requestDescription(item, detail.Description)
				})
			},
		})
	}
	ui.DynamicOn(live(a.requestHeaderFace), func(requestHeaderSignature) {
		if item, ok := a.selectedChangeRequest(); ok && a.requestCardShown(item) {
			a.timelineRow(a.avatarSize, !described, len(entries) == 0 && ended, func() {
				ui.Row().Style(a.avatarDisc(), s.Align(s.Center),
					s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Icon(mergeIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
				})
			}, func() { a.changeRequestCard(item) })
		}
	})
	for i, entry := range entries {
		first, last := i == 0 && !described, i == len(entries)-1 && ended
		if entry.System {
			a.timelineEvent(entry, first, last, detail.LabelNames, a.requestMarkdown)
		} else {
			a.activityThread(detail, entry, first, last)
		}
	}
	if hint != "" {
		a.timelineLocked(hint)
	}
	if writable {
		a.timelineWriter(timelineComposer{
			id: "request", draft: &a.changeRequests.commentDraft, page: a.chosenRequestURL, viewer: func() (string, string) { return a.requestViewer(detail) },
			busy: func() bool { return a.changeRequests.mutationBusy },
			post: func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: a.changeRequests.commentDraft})
			},
		})
	}
}

// requestViewer is who the comments are posted as, with their picture. It is
// read after the request itself, so what shows it has to follow it.
func (a *app) requestViewer(detail forge.Detail) (name, avatar string) {
	name, avatar = a.changeRequests.viewer, a.changeRequests.viewerAvatar
	if standing := a.changeRequests.standing; standing != nil && standing.Viewer != "" {
		name, avatar = standing.Viewer, standing.ViewerAvatar
	}
	if name == "" || avatar != "" {
		return name, avatar
	}
	if item, ok := a.selectedChangeRequest(); ok && strings.EqualFold(item.Author, name) {
		return name, item.AuthorAvatar
	}
	for _, person := range detail.Side.Participants {
		if strings.EqualFold(person.Username, name) && person.Avatar != "" {
			return name, person.Avatar
		}
	}
	for _, d := range detail.Discussions {
		if strings.EqualFold(d.Author, name) && d.AuthorAvatar != "" {
			return name, d.AuthorAvatar
		}
	}
	return name, ""
}

// requestAge says what last became of a request and how long ago: merged,
// closed or opened. An open one that was only touched lately must not read as
// new, so a last update is named as such, and only stands in for a time the
// server did not give.
func requestAge(item forge.ChangeRequest) string {
	return stateAge(item.State, item.CreatedAt, item.EndedAt, item.UpdatedAt)
}

func issueAge(issue forge.Issue) string {
	return stateAge(issue.State, issue.CreatedAt, issue.ClosedAt, issue.UpdatedAt)
}

func stateAge(state forge.State, created, ended, updated time.Time) string {
	what, when := "opened %s", created
	switch state {
	case forge.StateMerged:
		what, when = "merged %s", ended
	case forge.StateClosed:
		what, when = "closed %s", ended
	}
	if when.IsZero() {
		what, when = "updated %s", updated
	}
	if when.IsZero() {
		return ""
	}
	return trf(what, relativeTime(when))
}

// stateTimes are the full dates behind stateAge, in the reader's own time zone.
func stateTimes(state forge.State, created, ended, updated time.Time) string {
	var lines []string
	add := func(what string, when time.Time) {
		if !when.IsZero() {
			lines = append(lines, trf(what, requestTime(when)))
		}
	}
	add("opened %s", created)
	switch state {
	case forge.StateMerged:
		add("merged %s", ended)
	case forge.StateClosed:
		add("closed %s", ended)
	}
	add("updated %s", updated)
	return strings.Join(lines, "\n")
}
