package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// changeRequestDefaultListWidth leaves room for the state tabs, their large
// totals, and the search field without widening every other workspace list.
const changeRequestDefaultListWidth = float32(480)

type changeRequestsUIState struct {
	provider      forge.Provider
	newURL        string
	issuesURL     string
	page          int
	more          bool
	loadingMore   bool
	moreErr       string
	items         []forge.ChangeRequest
	selected      int
	list          listState
	listWidth     float32
	loading       bool
	loaded        bool
	err           string
	errorTitle    string
	token         uint64
	workContext   context.Context
	cancelWork    context.CancelFunc
	detail        *forge.Detail
	detailFor     string
	detailLoading bool
	detailErr     string
	detailToken   uint64
	commentDraft  string
	replyDraft    string
	replyFor      string
	expandedFile  string
	mutationBusy  bool
	mutationErr   string
	mutationToken uint64
	lineTarget    *forge.LineTarget
	lineDraft     string
	// readOnly is set when the token is known not to allow changes; every
	// control that would write is then hidden.
	readOnly bool
	// filter picks the list tab: 0 Open, 1 Merged, 2 Closed, 3 All.
	filter int
	// search is the box above the list; filters is what the Filter dialog applied.
	search      string
	filters     changeRequestFilterValues
	filterOpen  bool
	filterDraft changeRequestFilterValues
	filterErr   string
	// searchApplied is the text the shown list was fetched with.
	searchApplied string
	// afterAt and beforeAt back the date pickers; zero means not set.
	afterAt, beforeAt time.Time
	facets            forge.Facets
	facetsLoaded      bool
	facetsLoading     bool
	facetsToken       uint64
	tab               int
	rawMarkdown       bool
	showDisplay       bool
	md                markdown.Options
	// diffState draws the chosen file with the same viewer History uses.
	diffState *editor.DiffState
	diffKey   string
	diffErr   string
	// diffCache keeps the viewers of the files looked at just before, newest
	// first, so going back to one neither parses its patch again nor loses
	// its scroll position.
	diffCache []requestDiffEntry
	// wholeFiles holds the whole-file patches read from the host.
	wholeFiles map[string]string
	// activity is the timeline, sorted once for the detail it was built from.
	activity       requestActivityCache
	filesWidth     float32
	filesCollapsed bool
	diffMax        bool
	fileQuery      string
	fileSearch     ui.Element
	drawerSearch   ui.Element
	// fileList and drawerFileList scroll the changed files of the tab and of
	// the maximized drawer, which can both be built in one frame.
	fileList       listState
	drawerFileList listState
	drawerWidth    float32
	// threadFlip holds threads whose folded state differs from the default.
	threadFlip map[string]bool
	// fileSearchOpen shows the changed files' search field.
	fileSearchOpen bool
	// waitingDetails marks a load postponed until the repository's remotes are known.
	waitingDetails bool
	// cache keeps recent answers; it outlives a reset, as its keys name the
	// repository. shownKey is the cache key of the list on screen.
	cache    changeRequestCache
	shownKey string
	// historyOpen shows the dialog of recent searches.
	historyOpen bool
	// counts are the matches per state tab for the search countsKey names.
	counts    map[forge.StateFilter]int
	countsKey string
}

// requestDiffCacheSize bounds how many earlier files keep their viewer.
const requestDiffCacheSize = 6

type requestDiffEntry struct {
	key   string
	state *editor.DiffState
	err   string
}

// requestActivityCache holds the Activity entries in display order. It is valid
// while the loaded detail, and whether system events show, stay the same.
type requestActivityCache struct {
	valid   bool
	token   uint64
	system  bool
	entries []forge.Discussion
}

type forgeCommandSession interface {
	PullRequestTool(context.Context) (string, error)
	RunHostingCommand(context.Context, string, []string) (string, error)
}

func (a *app) resetChangeRequests() {
	if a.changeRequests.cancelWork != nil {
		a.changeRequests.cancelWork()
		a.changeRequests.workContext, a.changeRequests.cancelWork = nil, nil
	}
	a.changeRequests.waitingDetails = false
	a.changeRequests.shownKey = ""
	a.changeRequests.counts, a.changeRequests.countsKey = nil, ""
	a.changeRequests.provider = ""
	a.changeRequests.newURL, a.changeRequests.issuesURL = "", ""
	a.changeRequests.page, a.changeRequests.more = 0, false
	a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
	a.changeRequests.token++
	a.changeRequests.items = nil
	a.changeRequests.selected = -1
	a.changeRequests.loading = false
	a.changeRequests.loaded = false
	a.changeRequests.err, a.changeRequests.errorTitle = "", ""
	a.changeRequests.commentDraft = ""
	a.changeRequests.replyDraft = ""
	a.changeRequests.replyFor = ""
	a.changeRequests.threadFlip = nil
	a.changeRequests.fileSearchOpen = false
	a.changeRequests.fileQuery = ""
	a.changeRequests.expandedFile = ""
	a.changeRequests.mutationBusy = false
	a.changeRequests.mutationErr = ""
	a.changeRequests.mutationToken++
	a.changeRequests.lineTarget = nil
	a.changeRequests.lineDraft = ""
	a.changeRequests.readOnly = false
	a.changeRequests.search, a.changeRequests.searchApplied = "", ""
	a.changeRequests.filters = changeRequestFilterValues{}
	a.changeRequests.filterOpen = false
	a.changeRequests.historyOpen = false
	a.changeRequests.facets = forge.Facets{}
	a.changeRequests.facetsLoaded = false
	a.changeRequests.facetsLoading = false
	a.changeRequests.facetsToken++
	a.changeRequests.diffState, a.changeRequests.diffKey, a.changeRequests.diffErr = nil, "", ""
	a.changeRequests.diffCache = nil
	a.changeRequests.wholeFiles = nil
	a.changeRequests.diffMax = false
	a.changeRequests.activity = requestActivityCache{}
	a.resetChangeRequestDetail()
}

func (a *app) changeRequestWorkContext() context.Context {
	state := &a.changeRequests
	if state.workContext == nil {
		state.workContext, state.cancelWork = context.WithCancel(a.repositoryWork.Context())
	}
	return state.workContext
}

func (a *app) resetChangeRequestDetail() {
	a.changeRequests.detailToken++
	a.changeRequests.detail = nil
	a.changeRequests.detailFor = ""
	a.changeRequests.detailLoading = false
	a.changeRequests.detailErr = ""
}

// newChangeRequestURL is the page that starts a request, worked out from the
// address of a listed one: GitLab's .../-/merge_requests/N, GitHub's
// .../pull/N and Gitea's .../pulls/N each sit beside theirs.
func newChangeRequestURL(items []forge.ChangeRequest) string {
	return projectPageURL(items, "/-/merge_requests/new", "/compare")
}

// issuesURL is the project's issue list, worked out the same way.
func issuesURL(items []forge.ChangeRequest) string {
	return projectPageURL(items, "/-/issues", "/issues")
}

// projectPageURL appends a page to the project address found in a listed
// request's link: gitlab for a GitLab project, github for a GitHub one. Gitea
// and Forgejo keep GitHub's page names under .../pulls/N.
func projectPageURL(items []forge.ChangeRequest, gitlab, github string) string {
	for _, item := range items {
		if i := strings.Index(item.URL, "/merge_requests/"); i > 0 {
			return strings.TrimSuffix(item.URL[:i], "/-") + gitlab
		}
		if i := strings.Index(item.URL, "/pull/"); i > 0 {
			return item.URL[:i] + github
		}
		if i := strings.Index(item.URL, "/pulls/"); i > 0 && item.Provider == forge.Gitea {
			return item.URL[:i] + github
		}
	}
	return ""
}

// requestReadOnly: the first phase only reads. Nothing here changes the
// remote, whatever the token allows.
func (a *app) requestReadOnly() bool { return true }

// requestNumberPill is the #number badge of a list row; it opens the request's
// page in the browser.
func (a *app) requestNumberPill(item forge.ChangeRequest, color func() s.Color) {
	label := fmt.Sprintf("#%d", item.Number)
	if item.URL == "" || !ui.SafeToOpen(item.URL) || a.openExternalURL == nil {
		requestRowPill(label, color, nil)
		return
	}
	button := navButtonBase().Style(s.Padding(0), s.NoShrink(true), s.Radius(9)).
		Label(label).Tooltip(tr("Open this request in your browser"))
	button.OnClick(handler(func() { a.openExternalURL(item.URL) }))
	button.Children(func() { requestRowPill(label, color, nil) })
}

// requestRowPill is pill for a list row, whose colour follows the choice.
func requestRowPill(text string, color func() s.Color, icon *ui.SVG) {
	tint := restyled(func(t *ui.Theme) s.Attr { return s.TextColor(color()) })
	ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Padding(0, 7), s.NoShrink(true), s.Radius(9),
		restyled(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color())
			return s.Of(s.Background(c.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.5)))
		})).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(11), tint)
		}
		ui.Text(text).Style(s.FontWeight(s.Bold), s.SingleLine(true), smallText(2), tint)
	})
}

// requestRowChip is monoChip for a list row, whose colour follows the choice.
func (a *app) requestRowChip(name string, color func() s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Padding(0, 6), s.Shrink(1), s.MinWidth(0),
		restyled(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color())
			return s.Of(s.Background(c.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.35)), s.Radius(t.Radius))
		})).Children(func() {
		ui.Text(name).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), smallText(3),
			restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.TextColor(color()), s.Font(a.settings.BufferFont))
			}))
	})
}

// changeRequestPage is how many requests one read of the list returns.
const changeRequestPage = 50

// loadMoreChangeRequests reads the page after the listed requests, as the list
// is scrolled to its end.
func (a *app) loadMoreChangeRequests() {
	cr := &a.changeRequests
	if a.session == nil || cr.loading || cr.loadingMore || !cr.more || cr.moreErr != "" {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	query := a.changeRequestQuery()
	query.Page = cr.page + 1
	token, generation := cr.token, a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cr.loadingMore = true
	go func() {
		defer a.recoverBackground()
		items, err := client.Search(ctx, query, changeRequestPage)
		a.updateChanged(func() bool {
			if token != a.changeRequests.token || generation != a.generation {
				return false
			}
			cr := &a.changeRequests
			cr.loadingMore = false
			if err != nil {
				cr.moreErr = changeRequestErrorMessage(err)
				return true
			}
			seen := make(map[string]bool, len(cr.items))
			for _, item := range cr.items {
				seen[changeRequestKey(item)] = true
			}
			for _, item := range items {
				if !seen[changeRequestKey(item)] {
					cr.items = append(cr.items, item)
				}
			}
			cr.page = query.Page
			cr.more = len(items) >= changeRequestPage
			if listing, ok := cr.cache.lists[cr.shownKey]; ok {
				a.storeChangeRequestListing(listing.at)
				a.countListedChangeRequests(query)
			}
			return true
		})
	}()
}

func (a *app) failChangeRequests(err error) {
	a.changeRequests.err = changeRequestErrorMessage(err)
	detail := strings.ToLower(err.Error())
	switch {
	case strings.Contains(detail, "not logged in"), strings.Contains(detail, "not authenticated"),
		strings.Contains(detail, "authentication failed"), strings.Contains(detail, "http 401"),
		strings.Contains(detail, "please run: gh auth login"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a bitbucket access token"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a gitea access token"):
		a.changeRequests.errorTitle = "Sign in to view pull requests"
	case errors.Is(err, repository.ErrPullRequestSetup), unsupportedHost(err):
		a.changeRequests.errorTitle = "Git hosting setup required"
	default:
		a.changeRequests.errorTitle = "Unable to load pull requests"
	}
	a.notifyError(err)
}

// refreshChangeRequests reads the list from the provider again, whatever is
// cached.
func (a *app) refreshChangeRequests() {
	if a.session != nil && !a.changeRequests.loading {
		a.forgetChangeRequests()
	}
	a.loadChangeRequests()
}

func (a *app) loadChangeRequests() {
	if a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		// Drop the list and anything read under the old configuration, and
		// load nothing until one is applied again.
		a.resetChangeRequests()
		a.changeRequests.loaded = true
		a.changeRequests.err = tr(hostingNotAppliedMessage)
		a.notifyHostingNotApplied()
		return
	}
	if a.changeRequests.loading {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.loaded = true
		a.failChangeRequests(errors.New("This repository session cannot access hosting requests."))
		return
	}
	if a.repositoryDetailsLoading {
		// The remotes arrive with the details; matching the host before then fails.
		a.changeRequests.waitingDetails = true
		a.changeRequests.loading = true
		a.changeRequests.err = ""
		return
	}
	a.applyHostingHints(a.session)
	a.changeRequests.token++
	token := a.changeRequests.token
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	query := a.changeRequestQuery()
	key := a.changeRequestListKey(query)
	a.changeRequests.loading = true
	a.changeRequests.err = ""
	a.resetChangeRequestDetail()
	go func() {
		defer a.recoverBackground()
		items, err := client.Search(ctx, query, changeRequestPage)
		if ctx.Err() != nil {
			return
		}
		provider := forge.Provider("")
		if len(items) > 0 {
			provider = items[0].Provider
		} else if tool, toolErr := runner.PullRequestTool(ctx); toolErr == nil {
			switch tool {
			case "gh":
				provider = forge.GitHub
			case "glab":
				provider = forge.GitLab
			case repository.BitbucketCloudTool, repository.BitbucketServerTool:
				provider = forge.Bitbucket
			case repository.GiteaTool:
				provider = forge.Gitea
			}
		}
		caps, capsErr := client.Capabilities(ctx)
		a.updateChanged(func() bool {
			if token != a.changeRequests.token || generation != a.generation {
				return false
			}
			a.changeRequests.readOnly = capsErr == nil && !caps.CanWrite
			if provider != "" {
				a.changeRequests.provider = provider
			}
			a.changeRequests.loading = false
			a.changeRequests.loaded = true
			if err != nil {
				a.failChangeRequests(err)
				return true
			}
			a.changeRequests.items = items
			a.changeRequests.page = 1
			a.changeRequests.more = len(items) >= changeRequestPage
			a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
			if address := newChangeRequestURL(items); address != "" {
				a.changeRequests.newURL = address
			}
			if address := issuesURL(items); address != "" {
				a.changeRequests.issuesURL = address
			}
			a.changeRequests.shownKey = key
			a.storeChangeRequestListing(time.Now())
			a.loadChangeRequestCounts(query)
			if len(items) == 0 {
				a.changeRequests.selected = -1
			} else if a.changeRequests.selected < 0 || a.changeRequests.selected >= len(items) {
				a.changeRequests.list.Choose(0)
			}
			if a.changeRequests.selected >= 0 && a.changeRequests.selected < len(items) {
				a.loadChangeRequestDetail(items[a.changeRequests.selected], false)
			}
			return true
		})
	}()
}

// changeRequestFilterValues are the advanced filters, as typed.
type changeRequestFilterValues struct {
	Author, Assignee, Reviewer, Source, Target, Label, After, Before string
	Draft                                                            int
	OrderBy                                                          forge.SortField
	Sort                                                             forge.SortDirection
}

func (v changeRequestFilterValues) active() int {
	count := 0
	for _, text := range []string{v.Author, v.Assignee, v.Reviewer, v.Source, v.Target, v.Label, v.After, v.Before} {
		if strings.TrimSpace(text) != "" {
			count++
		}
	}
	if v.Draft != 0 {
		count++
	}
	return count
}

func (a *app) changeRequestQuery() forge.Query {
	v := a.changeRequests.filters
	orderBy := v.OrderBy
	if orderBy == "" {
		orderBy = forge.SortUpdated
	}
	direction := v.Sort
	if direction == "" {
		direction = forge.SortDescending
	}
	a.changeRequests.searchApplied = strings.TrimSpace(a.changeRequests.search)
	searchText, typed := parseChangeRequestSearch(a.changeRequests.search)
	pick := func(dialog, written string) string {
		if dialog = strings.TrimSpace(dialog); dialog != "" {
			return dialog
		}
		return written
	}
	draft := v.Draft
	if draft == 0 {
		draft = typed.Draft
	}
	return forge.Query{
		State: changeRequestFilters[a.changeRequests.filter].filter, Text: searchText,
		Author: pick(v.Author, typed.Author), Assignee: pick(v.Assignee, typed.Assignee), Reviewer: pick(v.Reviewer, typed.Reviewer),
		SourceBranch: pick(v.Source, typed.Source), TargetBranch: pick(v.Target, typed.Target), Label: pick(v.Label, typed.Label),
		UpdatedAfter: pick(v.After, typed.After), UpdatedBefore: pick(v.Before, typed.Before), Draft: forge.DraftFilter(draft),
		OrderBy: orderBy, Sort: direction,
	}
}

var changeRequestFilters = []struct {
	filter forge.StateFilter
	label  string
}{
	{forge.FilterOpen, "Open"}, {forge.FilterMerged, "Merged"}, {forge.FilterClosed, "Closed"}, {forge.FilterAll, "All"},
}

// chooseChangeRequestFilter switches the list tab and asks the provider for it.
func (a *app) chooseChangeRequestFilter() {
	a.rememberChangeRequestSelection()
	a.changeRequests.loading = false // drops the answer still on its way for the old tab
	a.changeRequests.items = nil
	a.changeRequests.selected = -1
	a.changeRequests.page, a.changeRequests.more = 0, false
	a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
	a.changeRequests.loaded = false
	a.changeRequests.err = ""
	// The next list starts from its top, not where the last one was scrolled.
	a.changeRequests.list.ScrollTo(0, s.Start)
	a.resetChangeRequestDetail()
	a.showChangeRequests()
}

// unsupportedHost reports a repository whose remotes no hosting service is set
// up for.
func unsupportedHost(err error) bool {
	return strings.Contains(err.Error(), "pull request actions support")
}

// changeRequestErrorMessage turns "cannot tell the provider" into what to do
// about it; any other failure keeps its own (redacted) text.
func changeRequestErrorMessage(err error) string {
	if unsupportedHost(err) {
		return tr("This repository's git remote uses a host the app cannot match to GitHub or GitLab. Open “Connect host”, enter your server address, and put this remote's host name in “Git remote host”.")
	}
	return safeError(err)
}

func changeRequestKey(item forge.ChangeRequest) string {
	return fmt.Sprintf("%s:%d", item.Provider, item.Number)
}

func (a *app) loadSelectedChangeRequestDetail(force bool) {
	if item, ok := a.selectedChangeRequest(); ok {
		a.loadChangeRequestDetail(item, force)
	}
}

func (a *app) loadChangeRequestDetail(item forge.ChangeRequest, force bool) {
	if a.session == nil {
		return
	}
	key := changeRequestKey(item)
	if !force && a.changeRequests.detailFor == key && (a.changeRequests.detailLoading || a.changeRequests.detail != nil) {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.detailErr = "This repository session cannot access hosting request details."
		return
	}
	a.changeRequests.detailToken++
	token := a.changeRequests.detailToken
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cacheKey := a.changeRequestCacheScope() + key
	a.changeRequests.detailFor = key
	a.changeRequests.detailErr = ""
	if entry, ok := a.changeRequests.cache.details[cacheKey]; ok && !force && cacheFresh(entry.at) && entry.updated.Equal(item.UpdatedAt) {
		cached := entry.detail
		a.changeRequests.detail = &cached
		a.changeRequests.detailLoading = false
		return
	}
	a.changeRequests.detail = nil
	a.changeRequests.detailLoading = true
	a.changeRequests.detailErr = ""
	go func() {
		defer a.recoverBackground()
		detail, err := client.Get(ctx, item)
		a.updateChanged(func() bool {
			if token != a.changeRequests.detailToken || generation != a.generation || a.changeRequests.detailFor != key {
				return false
			}
			a.changeRequests.detailLoading = false
			if err != nil {
				a.changeRequests.detailErr = safeError(err)
				return true
			}
			a.changeRequests.detail = &detail
			putBounded(&a.changeRequests.cache.details, cacheKey,
				changeRequestDetailEntry{detail: detail, updated: item.UpdatedAt, at: time.Now()},
				func(e changeRequestDetailEntry) time.Time { return e.at })
			return true
		})
	}()
}

func (a *app) beginChangeRequestMutation(mutation forge.Mutation) {
	item, ok := a.selectedChangeRequest()
	if !ok || a.session == nil || !a.canMutateGitWorkspace() || a.changeRequests.mutationBusy {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.mutationErr = "This repository session cannot update hosting requests."
		return
	}
	a.changeRequests.mutationToken++
	token := a.changeRequests.mutationToken
	generation := a.generation
	key := changeRequestKey(item)
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	a.changeRequests.mutationBusy = true
	a.changeRequests.mutationErr = ""
	go func() {
		defer a.recoverBackground()
		err := client.Mutate(ctx, item, mutation)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return false
			}
			a.changeRequests.mutationBusy = false
			selected, selectedOK := a.selectedChangeRequest()
			if !selectedOK || changeRequestKey(selected) != key {
				return true
			}
			if err != nil {
				a.changeRequests.mutationErr = safeError(err)
				return true
			}
			switch mutation.Kind {
			case forge.MutationComment:
				a.changeRequests.commentDraft = ""
			case forge.MutationReply:
				a.changeRequests.replyDraft = ""
				a.changeRequests.replyFor = ""
			case forge.MutationLineComment:
				a.changeRequests.lineTarget = nil
				a.changeRequests.lineDraft = ""
			}
			a.loadChangeRequestDetail(item, true)
			return true
		})
	}()
}

func (a *app) selectedChangeRequest() (forge.ChangeRequest, bool) {
	row := a.changeRequests.selected
	if row < 0 || row >= len(a.changeRequests.items) {
		return forge.ChangeRequest{}, false
	}
	return a.changeRequests.items[row], true
}

func changeRequestProviderName(provider forge.Provider) string {
	switch provider {
	case forge.GitLab:
		return "GitLab"
	case forge.Bitbucket:
		return "Bitbucket"
	case forge.Gitea:
		return "Gitea"
	}
	return "GitHub"
}

func changeRequestKind(provider forge.Provider) string {
	if provider == forge.GitLab {
		return "MR"
	}
	return "PR"
}
