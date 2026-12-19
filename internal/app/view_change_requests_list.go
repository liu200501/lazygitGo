package app

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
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

// requestIssueLink is the description-link template configured separately
// from the toolbar's project issue-list page.
func (a *app) requestIssueLink() string {
	if account, ok := a.requestHostingAccount(); ok {
		return account.IssueLink
	}
	return ""
}

func (a *app) requestIssuesURL() string {
	if account, ok := a.requestHostingAccount(); ok && account.IssuesURL != "" {
		return account.IssuesURL
	}
	return a.changeRequests.issuesURL
}

// changeRequestToolbarURLs falls back to the repository address when the list
// has no request URLs, such as a project with no open requests.
func (a *app) changeRequestToolbarURLs() (create, issues string) {
	if a.hostingNotApplied() {
		return "", ""
	}
	create, issues = a.changeRequests.newURL, a.requestIssuesURL()
	if create != "" && issues != "" {
		return create, issues
	}
	provider, project := a.changeRequestRemoteProject()
	if create == "" {
		create = defaultNewChangeRequestURL(provider, project)
	}
	if issues == "" && project != "" {
		issues = defaultHostingIssuesURL(provider, project)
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
	}
	return ""
}

func (a *app) changeRequestRemoteProject() (provider, project string) {
	account, bound := a.boundHostingAccount()
	if bound && account.Project != "" {
		projectURL, err := url.JoinPath(account.URL, account.Project)
		if err == nil {
			if web, ok := normalizeRemoteWebURL(projectURL); ok {
				return account.Provider, web
			}
		}
	}

	upstream := ""
	for _, branch := range a.snapshot.Branches {
		if branch.Name == a.snapshot.Branch {
			upstream = branch.UpstreamRemote
			break
		}
	}
	for _, remote := range a.snapshot.Remotes {
		remoteProvider, remoteProject := a.requestRemoteProject(remote, account, bound)
		if remoteProject == "" {
			continue
		}
		if remote.Name == upstream {
			return remoteProvider, remoteProject
		}
		if project == "" || remote.Name == "origin" {
			provider, project = remoteProvider, remoteProject
		}
	}
	return provider, project
}

func (a *app) requestRemoteProject(remote repository.Remote, account hostingAccount, bound bool) (string, string) {
	web := a.remoteWebAddress(remote)
	parsed, err := url.Parse(web)
	if err != nil || !strings.Contains(strings.Trim(parsed.Path, "/"), "/") {
		return "", ""
	}
	parsed.Path = remoteWebRepositoryPath(parsed.Path)
	parsed.RawPath, parsed.RawQuery, parsed.Fragment = "", "", ""
	parsed.ForceQuery = false
	remoteProject := parsed.String()
	var remoteProvider string
	if bound {
		host := strings.ToLower(parsed.Hostname())
		if host != hostingHostname(account.URL) && !slices.Contains(account.Aliases, host) {
			return "", ""
		}
		remoteProject, err = url.JoinPath(account.URL, parsed.EscapedPath())
		if err != nil {
			return "", ""
		}
		remoteProvider = account.Provider
	} else {
		switch strings.ToLower(parsed.Hostname()) {
		case "github.com":
			remoteProvider = hostingProviderGitHub
		case "gitlab.com":
			remoteProvider = hostingProviderGitLab
		case "bitbucket.org":
			remoteProvider = hostingProviderBitbucket
		case "codeberg.org":
			remoteProvider = hostingProviderGitea
		default:
			return "", ""
		}
	}
	return remoteProvider, remoteProject
}

func (a *app) changeRequestProjectLabel() string {
	project := ""
	for _, item := range a.changeRequests.items {
		project, _ = bitbucketRequestBase(item.URL)
		if project == "" && item.Provider == forge.Gitea {
			project, _ = giteaRequestBase(item.URL)
		}
		if project == "" {
			project, _ = requestWebBase(item.URL)
		}
		if project != "" {
			break
		}
	}
	if project == "" {
		_, project = a.changeRequestRemoteProject()
	}
	web, ok := normalizeRemoteWebURL(project)
	if !ok {
		return ""
	}
	parsed, err := url.Parse(web)
	if err != nil {
		return ""
	}
	return parsed.Host + strings.TrimRight(parsed.Path, "/")
}

var issueNumberPattern = regexp.MustCompile(`(^|[^\w&/#\[(])#(\d{3,})\b`)

// issueAddress is the address of issue id under template, and whether it is one
// to open.
func issueAddress(template, id string) (string, bool) {
	address := template + id
	if strings.Contains(template, "{id}") {
		address = strings.ReplaceAll(template, "{id}", id)
	}
	address = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(address)
	return address, ui.SafeToOpen(address)
}

// titleIssuePattern is issueNumberPattern for a title, which is plain text:
// "(#1234)" and "[#1234]" name an issue there, with no Markdown link to spare.
var titleIssuePattern = regexp.MustCompile(`(^|[^\w&/#])(#(\d{3,}))\b`)

// requestTitle shows a request's title with each #1234 in it a link, as in its
// description. Without the account's template, or a number, it is plain text.
func (a *app) requestTitle(title string) ui.Element {
	template := a.requestIssueLink()
	var matches [][]int
	if template != "" {
		matches = titleIssuePattern.FindAllStringSubmatchIndex(title, -1)
	}
	if len(matches) == 0 {
		return ui.Text(title)
	}
	return ui.RichText(func() {
		done := 0
		for _, m := range matches {
			from, to := m[4], m[5]
			address, ok := issueAddress(template, title[m[6]:m[7]])
			if !ok {
				continue
			}
			ui.Text(title[done:from])
			ui.Link(title[from:to], "").Tooltip(address).OnClick(handler(func() { a.openRequestLink(address) }))
			done = to
		}
		ui.Text(title[done:])
	})
}

// linkIssueNumbers turns each bare #1234 outside code into a Markdown link
// built from template. Without a template the text is left alone.
func linkIssueNumbers(text, template string) string {
	if template == "" || !strings.Contains(text, "#") {
		return text
	}
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") || strings.HasPrefix(strings.TrimSpace(line), "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 { // odd parts are inline code
			parts[j] = issueNumberPattern.ReplaceAllStringFunc(parts[j], func(match string) string {
				sub := issueNumberPattern.FindStringSubmatch(match)
				address, ok := issueAddress(template, sub[2])
				if !ok {
					return match
				}
				return sub[1] + "[#" + sub[2] + "](" + address + ")"
			})
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}

func (a *app) openRequestLink(link string) {
	if a.openExternalURL == nil || strings.HasPrefix(link, "#") {
		return
	}
	target, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return
	}
	if item, ok := a.selectedChangeRequest(); ok && !target.IsAbs() {
		if base, err := url.Parse(item.URL); err == nil {
			target = base.ResolveReference(target)
		}
	}
	if resolved := target.String(); ui.SafeToOpen(resolved) {
		a.openExternalURL(resolved)
	}
}

// requestMarkdown shows text rendered, or as the raw source when the user
// switched the code toggle on. Links are clickable in the rendered form.
func (a *app) requestMarkdown(text string) {
	ui.DynamicOn(live(func() bool { return a.changeRequests.rawMarkdown }), func(raw bool) {
		if raw {
			ui.Text(text).Selectable().Style(restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
			}))
			return
		}
		a.changeRequests.md.OnLink = a.openRequestLink
		markdown.View(linkIssueNumbers(text, a.requestIssueLink()), &a.changeRequests.md)
	})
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
	a.collapsibleContentPaneSplit(&a.changeRequests.listWidth, &a.workspacePaneCollapsed[sectionPullRequests],
		"Expand list pane", a.changeRequestListPane, a.changeRequestDetailPane)
}

func (a *app) changeRequestListPane() {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Icon(pullRequestIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Pull Request")).Style(s.FontWeight(s.Bold))
			ui.Show(liveBool(func() bool { return len(cr.items) > 0 }), func() {
				changeRequestCountBadge(func() (int, bool) { return len(cr.items), cr.more })
			})
			ui.Box().Style(s.Grow(1))
			listRefreshButton(listRefresh{label: "Refresh pull requests", tooltip: "Reload pull and merge requests from the server",
				busy: func() bool { return cr.loading }, run: a.refreshChangeRequests})
			if a.jjMode() {
				flatIconButton("New pull request", "Open the page that creates a pull or merge request", plusIcon, 14, 3,
					func() bool { return a.actionBusy || a.openExternalURL == nil }, a.openJJRequestForm)
			} else if a.canMutateGitWorkspace() {
				a.requestPageButton("New pull request", "Open the page that creates a pull or merge request", plusIcon,
					func() string { create, _ := a.changeRequestToolbarURLs(); return create })
			}
			a.requestPageButton("Issues", "Open this project's issues in your browser", issueIcon,
				func() string { _, issues := a.changeRequestToolbarURLs(); return issues })
			flatIconButton("Connect host", "Set the server address and access token", settingsIcon, 14, 3,
				nil, a.openHostingAccess)
			commitFilterButton("Filter by author, branch, label or date",
				func() bool { return cr.filters.active() > 0 }, a.openChangeRequestFilters)
			paneCollapseButton(&a.workspacePaneCollapsed[sectionPullRequests], "Collapse list pane")
		})
		project := ui.NewMemo(live(a.changeRequestProjectLabel))
		ui.Show(func() bool { return project.Get() != "" }, func() {
			ui.Text(project).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(project)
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
			input := ui.SearchField(query).
				Placeholder(tr("Search title or description, or @user for an author, then press Enter")).
				OnSubmit(handler(a.searchChangeRequests))
			recordedField(input.Element).Label(tr("Search pull requests")).Style(s.Grow(1))
			iconButton("Recent searches", "Show your recent searches", historyIcon, nil, a.openRequestSearches)
		})
		a.requestSearchBadges()
		ui.DynamicOn(live(a.changeRequestListState), func(state requestListState) {
			a.changeRequestListBody(state)
		})
	})
}

// requestPageButton opens a page of the hosting site, and rests while the
// repository gives no address for it.
func (a *app) requestPageButton(label, tooltip string, icon *ui.SVG, address func() string) {
	flatIconButton(label, tooltip, icon, 14, 3,
		func() bool { return address() == "" || a.openExternalURL == nil },
		func() {
			if target := address(); target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		})
}

// changeRequestStateTabs is the row of state tabs, each with its number once
// known. The tabs stay as their numbers change, so one keeps the focus.
func (a *app) changeRequestStateTabs() {
	selected := bindFunc(func() int { return a.changeRequests.filter }, func(v int) {
		a.changeRequests.filter = v
		a.chooseChangeRequestFilter()
	})
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(tr("Request state"))
	tabs.List.Style(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(4), s.NoShrink(true))
	tabs.List.Children(func() {
		for i, entry := range changeRequestFilters {
			label := live(func() string { return a.changeRequestTabLabel(entry.filter, tr(entry.label)) })
			tab := tabs.Tab().Label(label)
			tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 12), s.Radius(6), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Draw(func(p *ui.Painter, r ui.Rect) {
				if selected.Peek() == i {
					p.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, s.Palette.Accent, 1)
				}
			})
			tab.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
		}
	})
}

// requestListState says which of its faces the list pane shows.
type requestListState struct {
	kind       int // requestListLoading and below
	title      string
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
		return requestListState{kind: requestListFailed, title: cr.errorTitle, notApplied: a.hostingNotApplied()}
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
			guidance := "Check your Git hosting settings, then click Refresh to try again."
			buttonLabel := "Git hosting settings"
			if state.notApplied {
				title = "Git hosting is turned off"
				guidance = "Select a Git hosting configuration for this repository to see its pull requests."
				buttonLabel = "Set up configuration"
			}
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
			ui.Text(tr(guidance)).Style(muted, s.TextAlign(s.Center))
			navButton(tr(buttonLabel)).OnClick(handler(a.openHostingAccess))
		})
		return
	case requestListEmpty:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(live(func() string {
				if changeRequestFilters[cr.filter].filter == forge.FilterOpen &&
					cr.searchApplied == "" && cr.filters.active() == 0 {
					return tr("Connected · No open pull requests")
				}
				return tr("Connected · No matching pull requests")
			})).Style(muted, s.TextAlign(s.Center))
		})
		return
	}
	cr.list.NearEnd = 2
	cr.list.EndReached = func(int) { a.loadMoreChangeRequests() }
	cr.list.Chosen = func(int) { a.loadSelectedChangeRequestDetail(false) }
	a.keyboardList(&cr.list, func() []forge.ChangeRequest { return cr.items }, changeRequestKey, a.changeRequestRow).
		Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
	ui.Show(liveBool(func() bool { return cr.loadingMore }), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Fetching"))
			ui.Text(tr("Fetching…")).Style(muted)
		})
	}, func() {
		ui.Show(liveBool(func() bool { return cr.moreErr != "" }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				message := live(func() string { return cr.moreErr })
				ui.Text(message).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1)).Tooltip(message)
				navButton(tr("Retry")).OnClick(handler(func() {
					cr.moreErr = ""
					a.loadMoreChangeRequests()
				}))
			})
		})
	})
}

// changeRequestRow is one listed request. The card is the list row itself, so
// the chosen row's fill stops at the card's border; the gap between cards
// belongs to the list.
func (a *app) changeRequestRow(item forge.ChangeRequest, row ui.ListRow) {
	services := currentServices()
	// On the chosen row the accent fill is the background, so the badges
	// take its contrast color instead of their own.
	tone := func(own s.Color) func() s.Color {
		return func() s.Color {
			if row.Selected() {
				return s.Palette.AccentText
			}
			return own
		}
	}
	primary := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.Text)()) })
	muted := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.TextMuted)()) })
	// The chosen row's fill reaches the card's edge: a dark outline there
	// would read as a gap between the fill and the card.
	card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Overflow(s.Clip), s.BorderWidth(1),
		themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Padding(0, 10+scrollbarGutter(t), 0, 0), s.Radius(t.Radius+2))
		}),
		s.Dynamic(func() s.Attr {
			if row.Selected() {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.Border.Alpha(0.6))
		}))
	card.Children(func() {
		// On the All tab a colored bar fills the card's left edge and is
		// clipped by its rounded corners, so there is no gap around it.
		// The other tabs already say the state, so they have no bar. It
		// keeps its own color on the chosen row, where a contrast color
		// would vanish.
		ui.Show(liveBool(func() bool { return changeRequestFilters[a.changeRequests.filter].filter == forge.FilterAll }), func() {
			ui.Box().Style(s.Width(4), s.NoShrink(true), s.Background(a.requestStateColor(item.State))).
				Tooltip(requestStateLabel(item))
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(9), s.Align(s.Start), s.Padding(7, 0, 7, 10)).Children(func() {
			if item.Author != "" {
				a.personAvatar(item.Author, item.AuthorAvatar, 26)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(requestListTitle(item)).Style(s.FontWeight(s.Bold), s.SingleLine(true), primary).Tooltip(item.Title)
				ui.Row().Style(s.Gap(5), s.Wrap(true), s.Align(s.Center)).Children(func() {
					a.requestNumberPill(item, tone(s.Palette.TextMuted))
					if item.Draft {
						requestRowPill(tr("Draft"), tone(s.Palette.TextMuted), requestDraftIcon)
					}
					who := func() string {
						who := item.Author
						if age := relativeTime(item.UpdatedAt); age != "" {
							who = strings.TrimSpace(who + " · " + age)
						}
						return who
					}
					if who() != "" {
						ui.Text(live(who)).Style(s.SingleLine(true), muted, smallText(1))
					}
				})
				// Branches are badges; a long name is cut in its middle, where
				// the part that tells branches apart usually is.
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					a.requestRowChip(middleEllipsis(item.SourceBranch, 26), tone(s.Palette.Accent))
					ui.Text("→").Style(muted, smallText(2))
					// The usual target fades; an unusual one (a release branch) shows.
					target := s.Palette.Accent
					if isDefaultBranchName(item.TargetBranch) {
						target = s.Palette.TextMuted
					}
					a.requestRowChip(item.TargetBranch, tone(target))
				})
			})
		})
	})
	choose := handler(func() { a.chooseChangeRequestRow(row.Index()) })
	card.ObserveInput(a.rightClickChooses(choose))
	row.Element().PopoverMenu(func(m *ui.Menu) { a.changeRequestRowMenu(m, row.Index(), services) })
}

// requestHeaderSignature is what of the chosen request its header shows; the
// header is made again when it changes.
type requestHeaderSignature struct {
	key, title, labels, source, target, author, avatar, url, sourceRepo, issueLink string
	state                                                                          forge.State
	draft, crossRepo                                                               bool
	updated                                                                        int64
	detail                                                                         *forge.Detail
}

type requestBodySignature struct {
	key, err, hidden, issueLink string
	loading                     bool
	detail                      *forge.Detail
}

func (a *app) changeRequestDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() bool { _, ok := a.selectedChangeRequest(); return ok }), func(ok bool) {
			if !ok {
				a.emptyRegion("empty-change-request", tr("Select a pull or merge request"),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
					ui.Text(tr("Select a pull or merge request")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			ui.DynamicOn(live(func() requestHeaderSignature {
				item, _ := a.selectedChangeRequest()
				return requestHeaderSignature{
					key: changeRequestKey(item), title: item.Title, labels: strings.Join(item.Labels, "\x00"),
					source: item.SourceBranch, target: item.TargetBranch, author: item.Author, avatar: item.AuthorAvatar,
					url: item.URL, sourceRepo: item.SourceRepoURL, issueLink: a.requestIssueLink(), state: item.State,
					draft: item.Draft, crossRepo: item.CrossRepo, updated: item.UpdatedAt.UnixNano(),
					detail: a.changeRequests.detail,
				}
			}), func(requestHeaderSignature) {
				if item, ok := a.selectedChangeRequest(); ok {
					a.changeRequestHeader(item)
				}
			})
			ui.DynamicOn(live(func() requestBodySignature {
				item, _ := a.selectedChangeRequest()
				cr := &a.changeRequests
				return requestBodySignature{
					key: changeRequestKey(item), err: cr.detailErr, loading: cr.detailLoading, detail: cr.detail,
					hidden: strings.Join(a.settings.HiddenRequestParts, ","), issueLink: a.requestIssueLink(),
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
		})
	})
}

func changeRequestCountBadge(state func() (count int, more bool)) {
	ui.Badge(live(func() string {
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
	approveHead := ""
	if a.changeRequests.detail != nil {
		approveHead = a.changeRequests.detail.HeadSHA
	}
	ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number),
				tr("Open this request in your browser"), item.URL)
			a.requestTitle(item.Title).Selectable().Style(s.FontSize(19), s.FontWeight(s.Bold))
		})
		flatIconButton("Open in browser", "Open this request on "+changeRequestProviderName(item.Provider), externalLinkIcon, 15, 4,
			func() bool { return item.URL == "" || a.openExternalURL == nil }, func() { a.openExternalURL(item.URL) })
		flatIconButton("Refresh request details", "Reload files, commits and discussions", refreshIcon, 15, 4,
			func() bool { return a.changeRequests.detailLoading }, func() { a.loadSelectedChangeRequestDetail(true) })
		flatIconButton("Display options", "Choose which parts to show", settingsIcon, 15, 4,
			nil, func() { a.changeRequests.showDisplay = !a.changeRequests.showDisplay })
		if !a.requestReadOnly() {
			navPrimaryButton(tr("Approve")).
				Disabled(liveBool(func() bool {
					return a.changeRequests.mutationBusy || item.State != forge.StateOpen || approveHead == ""
				})).
				OnClick(handler(func() {
					a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationApprove, HeadSHA: approveHead})
				}))
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		a.requestStatePill(item)
		if item.Draft {
			pill(tr("Draft"), s.Palette.TextMuted, requestDraftIcon)
		}
		for _, label := range item.Labels {
			a.requestLabel(label)
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if item.Author != "" {
			a.personAvatar(item.Author, item.AuthorAvatar, 22)
			ui.Text(item.Author).Style(s.FontWeight(s.Bold))
		}
		ui.Text(tr("requested to merge")).Style(muted)
		a.branchChip(item, item.SourceBranch, true)
		ui.Text(tr("into")).Style(muted)
		a.branchChip(item, item.TargetBranch, false)
		if age := relativeTime(item.UpdatedAt); age != "" {
			ui.Text(live(func() string { return relativeTime(item.UpdatedAt) })).Style(muted).Tooltip(requestTime(item.UpdatedAt))
		}
	})
	a.changeRequestUpdateNotice(item)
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

// changeRequestUpdateNotice points a request that conflicts or is behind at
// the one-step branch update. The page itself stays read-only: the update runs
// on the local repository, the same as the Branches menu, and the forge only
// sees the push the user makes afterwards.
func (a *app) changeRequestUpdateNotice(item forge.ChangeRequest) {
	detail := a.changeRequests.detail
	if detail == nil || item.State != forge.StateOpen || item.CrossRepo || item.SourceBranch == "" || item.TargetBranch == "" {
		return
	}
	conflicts, needs := requestNeedsUpdate(detail.MergeStatus)
	if !needs {
		return
	}
	message, color := tr("This request is behind its target branch."), s.Palette.Warning
	if conflicts {
		message, color = tr("This request has conflicts with its target branch."), s.Palette.Danger
	}
	ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Text(message).Style(s.TextColor(color), s.FontWeight(s.Bold))
		if !a.canMutateGitWorkspace() {
			return
		}
		navButton(tr("Update branch")).
			Disabled(liveBool(func() bool { return a.actionBusy || a.session == nil || a.requestRemoteName() == "" })).
			Tooltip(tr("Check the branch out and rebase it onto the target branch")).
			OnClick(handler(func() { a.confirmUpdateRequestBranch(item, a.requestRemoteName()) }))
	})
}

// requestRemoteName is the remote the request's branches live on: origin when
// there is one, else the first remote.
func (a *app) requestRemoteName() string {
	name := ""
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == "origin" {
			return remote.Name
		}
		if name == "" {
			name = remote.Name
		}
	}
	return name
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
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 8) }))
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
					iconTextButton("Done", "Close", commandSuccessIcon, true, closeModal)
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

// changeRequestTabs is GitLab's Overview / Commits / Changes strip, each with
// a count. Parts the user turned off leave the strip or the Overview.
func (a *app) changeRequestTabs(detail forge.Detail) {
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
	if a.changeRequests.tab >= len(tabs) {
		a.changeRequests.tab = 0
	}
	chosen := func() int { return min(max(a.changeRequests.tab, 0), len(tabs)-1) }
	strip := ui.TabsBase(bind(&a.changeRequests.tab))
	recordedInput(strip.List)
	strip.List.Style(s.Direction(s.Horizontal), s.Gap(2), s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true))
	strip.List.Children(func() {
		for i, tab := range tabs {
			element := strip.Tab().Label(tab.label).Style(s.Padding(0, 12), s.Radius(0))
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
							ui.Badge(strconv.Itoa(tab.count))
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
		if detail.MergeStatus != "" {
			ui.Box().Style(s.Grow(1))
			pill(decisionLabel(detail.MergeStatus), decisionColor(detail.MergeStatus), nil)
		}
	})
	ui.Divider()
	mutationError := func() {
		ui.Show(liveBool(func() bool { return a.changeRequests.mutationErr != "" }), func() {
			ui.Text(live(func() string { return a.changeRequests.mutationErr })).Style(s.TextColor(s.Palette.Danger))
		})
	}
	type shown struct {
		id      string
		diffMax bool
	}
	ui.DynamicOn(live(func() shown {
		id := tabs[chosen()].id
		return shown{id, id == requestPartChanges && a.changeRequests.diffMax}
	}), func(page shown) {
		if page.id == requestPartChanges {
			mutationError()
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
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 0, 12)).Children(func() {
				mutationError()
				switch page.id {
				case requestPartCommits:
					a.changeRequestCommits(detail)
				case requestPartChecks:
					a.changeRequestChecks(detail)
				default:
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(14)).Children(func() { a.changeRequestOverview(detail) })
						if a.requestPartVisible(requestPartSidebar) {
							a.changeRequestSidebar(detail)
						}
					})
				}
			})
		})
	})
}

func (a *app) changeRequestOverview(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	boxed := s.Of(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }))
	if a.requestPartVisible(requestPartDescription) {
		ui.Column().Style(boxed, s.Gap(8), s.Padding(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.Grow(1))
				rendered := func(on, off string) func() string {
					return live(func() string {
						if a.changeRequests.rawMarkdown {
							return tr(on)
						}
						return tr(off)
					})
				}
				flatIconButton("Show raw Markdown", "Show the Markdown source", rawMarkdownIcon, 15, 4, nil,
					func() { a.changeRequests.rawMarkdown = !a.changeRequests.rawMarkdown }).
					Label(rendered("Show rendered Markdown", "Show raw Markdown")).
					Tooltip(rendered("Show the rendered description", "Show the Markdown source"))
			})
			if strings.TrimSpace(detail.Description) == "" {
				ui.Text(tr("No description provided")).Style(muted)
			} else {
				a.requestMarkdown(detail.Description)
			}
		})
	}
	if !a.requestReadOnly() {
		ui.Column().Style(boxed, s.Gap(7), s.Padding(10)).Children(func() {
			ui.TextArea(bind(&a.changeRequests.commentDraft)).Placeholder(tr("Write a comment using Markdown")).Label(tr("Add comment")).Style(s.Height(72))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				navPrimaryButton(tr("Post comment")).
					Disabled(liveBool(func() bool {
						return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.commentDraft) == ""
					})).
					OnClick(handler(func() {
						a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: a.changeRequests.commentDraft})
					}))
			})
		})
	}
	if a.requestPartVisible(requestPartDiscussions) {
		a.changeRequestDiscussions(detail)
	}
}
