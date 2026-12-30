package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// changeRequestDefaultListWidth leaves room for the state tabs, their large
// totals, and the search field without widening every other workspace list.
const changeRequestDefaultListWidth = float32(480)

type changeRequestsUIState struct {
	provider      forge.Provider
	newURL        string
	issuesURL     string
	page          int
	next          string // where the page after those read begins
	more          bool
	loadingMore   bool
	moreErr       string
	items         []forge.ChangeRequest
	skipped       []int // of the list, those that could not be read, by number
	selected      int
	list          listState
	listWidth     float32
	loading       bool
	loaded        bool
	err           string
	errorTitle    string
	errRemedy     string // what to do about err, as UI text; empty where nothing is known
	token         uint64
	workContext   context.Context
	cancelWork    context.CancelFunc
	detail        *forge.Detail
	detailFor     string
	detailLoading bool
	// detailRereading says the shown request is being read again, after a
	// comment or a refresh; what is shown stays until the answer is in.
	detailRereading bool
	// quiet says that what is being read or changed leaves the merge card as
	// it is until the answer is in: a comment, or a look for news.
	quiet bool
	// checking is a look for what is new, checkedAt the last one, and news
	// what it found of the conversation on screen.
	checking   bool
	checkedAt  time.Time
	news       *requestNews
	shownQuery forge.Query
	// standingPending says what can be done to the request is being read.
	standingPending bool
	// pageScroll is how far down the request's page is, of pageScrollFor.
	pageScroll    *ui.ScrollState
	paneScroll    *ui.ScrollState // of the header with the page, in a small window
	pageScrollFor string
	detailErr     string
	detailToken   uint64
	commentDraft  string
	replyDraft    string
	replyFor      string
	expandedFile  string
	mutationBusy  bool
	mutationErr   string
	// unreadTold is what the last notice of unread parts said.
	unreadTold    string
	mutationToken uint64
	// checkLog is the log of a check being read; rerunBusy says checks are
	// being started again.
	checkLog  checkLogUIState
	rerunBusy bool
	// draftFor is the request the drafts above and below belong to; drafts
	// keeps those of the others, so none is posted to the wrong one.
	draftFor   string
	drafts     map[string]requestDrafts
	lineTarget *forge.LineTarget
	lineDraft  string
	// review is what waits to be sent as a review; reviewing shows its dialog,
	// and noteSerial numbers its comments.
	review     requestReview
	reviewing  bool
	noteSerial int
	// lineReveal is the line of the diff to scroll to.
	lineReveal *requestPlace
	// lineBoxReveal counts the frames that still look whether the comment box
	// is in view.
	lineBoxReveal int
	// editFor is the comment being rewritten, and editDraft its new text.
	editFor, editDraft string
	// editor is the dialog of the title and the description.
	editor requestEditor
	// putAway holds the unsent text of the threads and lines whose box is
	// closed because another was opened.
	putAway map[string]string
	// mdDetail is the detail md loads the pictures of.
	mdDetail  *forge.Detail
	lineSide  editor.DiffSide
	diffLines requestDiffLines
	// readOnly is why the token allows no changes, as UI text, and empty where
	// it does; every control that would write is then hidden.
	readOnly string
	// standing is what can be done to the selected request; nil until read.
	standing    *forge.Standing
	standingErr string
	// viewer is the account the last standing was read with, kept while
	// another request's is on its way.
	viewer, viewerAvatar string
	// created is a request just opened here. A host's listing can lag behind
	// it (GitHub's goes through search), so it is added until listed.
	created *forge.ChangeRequest
	// filter picks the list tab: 0 Open, 1 Merged, 2 Closed, 3 All.
	filter int
	// search is the box above the list; filters is what the Filter dialog applied.
	search      string
	filters     changeRequestFilterValues
	filterOpen  bool
	filterDraft changeRequestFilterValues
	filterErr   string
	// filterTab is the tab the Filter dialog goes to.
	filterTab int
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
	// md is kept per request, whose address places its pictures.
	md     *hostedReading
	mdPage string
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
	// threadHeights is the room each discussion takes in the diff, threadAt
	// the one stepped to, and threadReveal the one still to scroll to.
	threadHeights          map[string]float32
	threadAt, threadReveal string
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
	valid bool
	// of is the detail the entries were taken from. A read's number would
	// not do: the old detail stays on screen while the next is read.
	of      *forge.Detail
	system  bool
	entries []forge.Discussion
}

// requestDrafts is what is being written to one request, and why its last
// change failed.
type requestDrafts struct {
	comment, reply, replyFor, line string
	lineTarget                     *forge.LineTarget
	lineSide                       editor.DiffSide
	review                         requestReview
	edit, editFor                  string
	err                            string
}

func (cr *changeRequestsUIState) draftsOf(key string) requestDrafts {
	if key != cr.draftFor {
		return cr.drafts[key]
	}
	return requestDrafts{
		comment: cr.commentDraft, reply: cr.replyDraft, replyFor: cr.replyFor, line: cr.lineDraft,
		lineTarget: cr.lineTarget, lineSide: cr.lineSide, review: cr.review, edit: cr.editDraft, editFor: cr.editFor, err: cr.mutationErr,
	}
}

func (cr *changeRequestsUIState) setDraftsOf(key string, d requestDrafts) {
	if key != cr.draftFor {
		if cr.drafts == nil {
			cr.drafts = map[string]requestDrafts{}
		}
		cr.drafts[key] = d
		return
	}
	cr.commentDraft, cr.replyDraft, cr.replyFor, cr.lineDraft = d.comment, d.reply, d.replyFor, d.line
	cr.lineTarget, cr.lineSide, cr.mutationErr = d.lineTarget, d.lineSide, d.err
	cr.review, cr.editDraft, cr.editFor = d.review, d.edit, d.editFor
}

func lineDraftKey(request string, target *forge.LineTarget, side editor.DiffSide) string {
	return fmt.Sprintf("%s\x00line\x00%s\x00%d\x00%d\x00%d\x00%d\x00%d", request, target.Path, target.OldLine, target.NewLine,
		target.StartOldLine, target.StartNewLine, side)
}

func replyDraftKey(request, id string) string { return request + "\x00reply\x00" + id }

// swapDraft keeps text, what is written in the box being closed, and returns
// what was left in the one being opened.
func (cr *changeRequestsUIState) swapDraft(closing, text, opening string) string {
	if closing == opening {
		return text
	}
	if cr.putAway == nil {
		cr.putAway = map[string]string{}
	}
	if closing != "" && strings.TrimSpace(text) != "" {
		cr.putAway[closing] = text
	}
	kept := cr.putAway[opening]
	delete(cr.putAway, opening)
	return kept
}

// openReply opens the reply box of a thread.
func (cr *changeRequestsUIState) openReply(id string) {
	closing := ""
	if cr.replyFor != "" {
		closing = replyDraftKey(cr.draftFor, cr.replyFor)
	}
	cr.replyDraft = cr.swapDraft(closing, cr.replyDraft, replyDraftKey(cr.draftFor, id))
	cr.replyFor = id
}

// openLine opens the comment box of a line.
func (cr *changeRequestsUIState) openLine(target *forge.LineTarget, side editor.DiffSide) {
	closing := ""
	if cr.lineTarget != nil {
		closing = lineDraftKey(cr.draftFor, cr.lineTarget, cr.lineSide)
	}
	cr.lineDraft = cr.swapDraft(closing, cr.lineDraft, lineDraftKey(cr.draftFor, target, side))
	cr.lineTarget, cr.lineSide, cr.review.editing = target, side, 0
}

// showDraftsOf puts away the drafts of the request shown before and takes out
// those of the one shown now.
func (cr *changeRequestsUIState) showDraftsOf(key string) {
	if key == cr.draftFor {
		return
	}
	before, left := cr.draftFor, cr.draftsOf(cr.draftFor)
	next := cr.drafts[key]
	delete(cr.drafts, key)
	cr.draftFor = key
	cr.setDraftsOf(key, next)
	if before != "" {
		cr.setDraftsOf(before, left)
	}
}

type forgeCommandSession interface {
	PullRequestTool(context.Context) (string, error)
	RunHostingCommand(context.Context, string, []string) (string, error)
}

// loadWaitingRequests reads the list that waited for the repository's details.
func (a *app) loadWaitingRequests() {
	if a.changeRequests.waitingDetails && (!a.repositoryDetailsLoading || len(a.snapshot.Remotes) > 0) {
		a.changeRequests.waitingDetails, a.changeRequests.loading = false, false
		a.refreshChangeRequests()
	}
}

func (a *app) resetChangeRequests() {
	if a.changeRequests.cancelWork != nil {
		a.changeRequests.cancelWork()
		a.changeRequests.workContext, a.changeRequests.cancelWork = nil, nil
	}
	a.changeRequests.waitingDetails = false
	a.changeRequests.shownKey = ""
	a.changeRequests.md = nil
	a.changeRequests.counts, a.changeRequests.countsKey = nil, ""
	a.changeRequests.provider = ""
	a.changeRequests.newURL, a.changeRequests.issuesURL = "", ""
	a.changeRequests.page, a.changeRequests.next, a.changeRequests.more = 0, "", false
	a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
	a.changeRequests.token++
	a.changeRequests.items, a.changeRequests.skipped = nil, nil
	a.changeRequests.selected = -1
	a.changeRequests.loading = false
	a.changeRequests.loaded = false
	a.changeRequests.err, a.changeRequests.errorTitle, a.changeRequests.errRemedy = "", "", ""
	a.changeRequests.commentDraft = ""
	a.changeRequests.replyDraft = ""
	a.changeRequests.replyFor = ""
	a.changeRequests.threadFlip, a.changeRequests.threadHeights = nil, nil
	a.changeRequests.threadAt, a.changeRequests.threadReveal = "", ""
	a.changeRequests.fileSearchOpen = false
	a.changeRequests.fileQuery = ""
	a.changeRequests.expandedFile = ""
	a.changeRequests.mutationBusy = false
	a.changeRequests.mutationErr = ""
	a.changeRequests.mutationToken++
	a.changeRequests.rerunBusy = false
	a.closeCheckLog()
	a.changeRequests.lineTarget = nil
	a.changeRequests.lineDraft = ""
	a.changeRequests.review, a.changeRequests.reviewing = requestReview{}, false
	a.changeRequests.editFor, a.changeRequests.editDraft = "", ""
	a.changeRequests.editor = requestEditor{}
	a.changeRequests.draftFor, a.changeRequests.drafts, a.changeRequests.putAway = "", nil, nil
	a.changeRequests.readOnly = ""
	a.changeRequests.created = nil
	a.changeRequests.viewer, a.changeRequests.viewerAvatar = "", ""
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
	a.changeRequests.standing, a.changeRequests.standingErr = nil, ""
	a.changeRequests.detailFor = ""
	a.changeRequests.detailLoading = false
	a.changeRequests.detailRereading = false
	a.changeRequests.standingPending = false
	a.changeRequests.detailErr = ""
	a.changeRequests.news, a.changeRequests.quiet = nil, false
}

// newChangeRequestURL is the page that starts a request, worked out from the
// address of a listed one: GitLab's .../-/merge_requests/N, GitHub's
// .../pull/N, Gitea's .../pulls/N and Bitbucket's .../pull-requests/N each sit
// beside theirs.
func newChangeRequestURL(items []forge.ChangeRequest) string {
	for _, item := range items {
		if base, ok := bitbucketRequestBase(item.URL); ok && item.Provider == forge.Bitbucket {
			return bitbucketNewRequestURL(base)
		}
	}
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

// requestReadOnly hides every control that would change the remote: for a
// provider this app only reads, a read-only token, or a read-only workspace.
func (a *app) requestReadOnly() bool {
	item, ok := a.selectedChangeRequest()
	return !ok || !forge.CanWrite(item.Provider) || a.changeRequests.readOnlyReason() != "" || !a.canWriteToHost()
}

// readOnlyReason is why nothing about the chosen request can be changed: the
// token, or what the server said of the repository. It is empty where it can.
func (cr *changeRequestsUIState) readOnlyReason() string {
	if cr.readOnly == "" && cr.standing != nil {
		return cr.standing.ReadOnly
	}
	return cr.readOnly
}

// requestNumberLink is the #number of a list row; it opens the request's page
// in the browser.
func (a *app) requestNumberLink(item forge.ChangeRequest) {
	label := fmt.Sprintf("#%d", item.Number)
	number := func() ui.Element {
		return ui.Text(label).Style(s.SingleLine(true), s.NoShrink(true), smallText(1))
	}
	if item.URL == "" || !ui.SafeToOpen(item.URL) || a.openExternalURL == nil {
		number().Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	button := navButtonBase().Style(s.Padding(0), s.NoShrink(true), cornerRadius(3),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Accent))).
		Label(label).Tooltip(tr("Open this request in your browser"))
	button.OnClick(handler(func() { a.openExternalURL(item.URL) }))
	button.Children(func() { number() })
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

// A list of requests or issues begins with a short page, which is there soonest,
// and goes on with longer ones, for fewer calls.
const (
	hostingFirstPage = 20
	hostingNextPage  = 30
)

func (a *app) mayLoadMoreChangeRequests() bool {
	cr := &a.changeRequests
	return a.session != nil && !cr.loading && !cr.loadingMore && cr.more && cr.moreErr == ""
}

// loadMoreChangeRequests reads the page after the listed requests, as few of
// them are left below those in view.
func (a *app) loadMoreChangeRequests() {
	cr := &a.changeRequests
	if !a.mayLoadMoreChangeRequests() {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	// The mark is of the list on screen, whatever was typed into the search since.
	query, after := cr.shownQuery, cr.next
	token, generation := cr.token, a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cr.loadingMore = true
	go func() {
		defer a.recoverBackground()
		page, err := client.SearchPage(ctx, query, after, hostingNextPage)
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
			for _, item := range page.Items {
				if !seen[changeRequestKey(item)] {
					cr.items = append(cr.items, item)
				}
			}
			cr.skipped = forge.JoinSkipped(cr.skipped, page.Skipped)
			cr.page++
			cr.next, cr.more = page.Next, page.Next != ""
			a.loadReviewDecisions(client, page.Undecided)
			if listing, ok := cr.cache.lists[cr.shownKey]; ok {
				a.storeChangeRequestListing(listing.at)
				a.countListedChangeRequests(query)
			}
			return true
		})
	}()
}

// loadReviewDecisions fills in what the reviewers said of requests just listed
// without it.
func (a *app) loadReviewDecisions(client forge.Client, undecided []string) {
	if len(undecided) == 0 {
		return
	}
	ctx, generation := a.changeRequestWorkContext(), a.generation
	go func() {
		defer a.recoverBackground()
		// The rows do without them where they cannot be read.
		decisions, err := client.ReviewDecisions(ctx, undecided)
		if err != nil || ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			cr := &a.changeRequests
			if generation != a.generation || ctx.Err() != nil {
				return false
			}
			// Another tab may be showing by now, and this one be kept for later.
			for key, listing := range cr.cache.lists {
				if strings.HasPrefix(key, a.changeRequestCacheScope()) {
					listing.items, _ = withReviewDecisions(listing.items, decisions)
					cr.cache.lists[key] = listing
				}
			}
			items, changed := withReviewDecisions(cr.items, decisions)
			cr.items = items
			return changed
		})
	}()
}

func withReviewDecisions(items []forge.ChangeRequest, decisions map[int]string) ([]forge.ChangeRequest, bool) {
	changed := false
	for i, item := range items {
		if decision, ok := decisions[item.Number]; ok && decision != item.ReviewDecision {
			if !changed {
				items, changed = slices.Clone(items), true
			}
			items[i].ReviewDecision = decision
		}
	}
	return items, changed
}

// loadRequestCapabilities reads what the credentials allow, which the list does
// not wait for.
func (a *app) loadRequestCapabilities(client forge.Client) {
	ctx, generation := a.changeRequestWorkContext(), a.generation
	answer := readCapabilities(ctx, client)
	go func() {
		defer a.recoverBackground()
		caps := <-answer
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			cr := &a.changeRequests
			if generation != a.generation || ctx.Err() != nil {
				return false
			}
			for key, listing := range cr.cache.lists {
				if strings.HasPrefix(key, a.changeRequestCacheScope()) {
					listing.readOnly = caps.ReadOnly
					cr.cache.lists[key] = listing
				}
			}
			if cr.readOnly == caps.ReadOnly {
				return false
			}
			cr.readOnly = caps.ReadOnly
			return true
		})
	}()
}

func (a *app) failChangeRequests(err error) {
	err = a.explainRoute(forge.ExplainList(err))
	a.changeRequests.err, a.changeRequests.errRemedy = changeRequestErrorMessage(err), ""
	detail := strings.ToLower(err.Error())
	var known *forge.AccessError
	if errors.As(err, &known) {
		a.changeRequests.errRemedy = known.Hint
	}
	switch {
	case known != nil && (known.Hint == forge.HintSignInRejected || known.Hint == forge.HintAnonymousAccess):
		a.changeRequests.errorTitle = "Sign in to view pull requests"
	case strings.Contains(detail, "not logged in"), strings.Contains(detail, "not authenticated"),
		strings.Contains(detail, "authentication failed"), strings.Contains(detail, "http 401"),
		strings.Contains(detail, "please run: gh auth login"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a bitbucket access token"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a gitea access token"):
		a.changeRequests.errorTitle = "Sign in to view pull requests"
	case errors.Is(err, repository.ErrPullRequestSetup), errors.Is(err, repository.ErrNoRemote), unsupportedHost(err):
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
	if a.repositoryDetailsLoading && len(a.snapshot.Remotes) == 0 {
		// The remotes arrive with the details; matching the host before then
		// fails. After an action those known before are still there.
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
	a.changeRequests.loading, a.changeRequests.checking = true, false
	a.changeRequests.err = ""
	a.resetChangeRequestDetail()
	a.loadRequestCapabilities(client)
	go func() {
		defer a.recoverBackground()
		page, err := client.SearchPage(ctx, query, "", hostingFirstPage)
		items := page.Items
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
			case repository.GerritTool:
				provider = forge.Gerrit
			}
		}
		a.updateChanged(func() bool {
			if token != a.changeRequests.token || generation != a.generation {
				return false
			}
			if provider != "" {
				a.changeRequests.provider = provider
			}
			a.changeRequests.loading = false
			a.changeRequests.loaded = true
			if err != nil {
				a.failChangeRequests(err)
				return true
			}
			items = a.withCreatedRequest(items)
			a.changeRequests.items, a.changeRequests.skipped = items, page.Skipped
			a.changeRequests.page = 1
			a.changeRequests.next, a.changeRequests.more = page.Next, page.Next != ""
			a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
			if address := newChangeRequestURL(items); address != "" {
				a.changeRequests.newURL = address
			}
			if address := issuesURL(items); address != "" {
				a.changeRequests.issuesURL = address
			}
			a.changeRequests.shownKey, a.changeRequests.shownQuery = key, query
			a.changeRequests.checkedAt = time.Now()
			a.storeChangeRequestListing(time.Now())
			a.loadReviewDecisions(client, page.Undecided)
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

// parts names each advanced filter in force, one text for each.
func (v changeRequestFilterValues) parts() []string {
	parts := filterParts(filterPart{"Author", v.Author}, filterPart{"Assignee", v.Assignee}, filterPart{"Reviewer", v.Reviewer},
		filterPart{"Source branch", v.Source}, filterPart{"Target branch", v.Target}, filterPart{"Label", v.Label},
		filterPart{"Updated after", v.After}, filterPart{"Updated before", v.Before})
	switch v.Draft {
	case 1:
		parts = append(parts, tr("Only drafts"))
	case 2:
		parts = append(parts, tr("Exclude drafts"))
	}
	if order := v.order(); order != "" {
		parts = append(parts, order)
	}
	return parts
}

// order names an order other than the usual one, newest update first.
func (v changeRequestFilterValues) order() string {
	return filterOrderPart(changeRequestSortChoices(forge.GitLab), v.OrderBy, v.Sort)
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
	a.changeRequests.items, a.changeRequests.skipped = nil, nil
	a.changeRequests.selected = -1
	a.changeRequests.page, a.changeRequests.next, a.changeRequests.more = 0, "", false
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
// about it, and puts the remedy of any other failure, where there is one, ahead
// of its own (redacted) words.
func changeRequestErrorMessage(err error) string {
	if unsupportedHost(err) {
		return tr("This repository's git remote uses a host the app cannot match to GitHub or GitLab. Open “Connect host”, enter your server address, and put this remote's host name in “Git remote host”.")
	}
	var known *forge.AccessError
	if errors.As(forge.ExplainList(err), &known) {
		return tr(known.Hint) + "\n\n" + strings.Join(strings.Fields(safeError(known.Err)), " ")
	}
	return safeError(err)
}

func changeRequestKey(item forge.ChangeRequest) string {
	return fmt.Sprintf("%s:%d", item.Provider, item.Number)
}

func (a *app) loadSelectedChangeRequestDetail(force bool) {
	if item, ok := a.selectedChangeRequest(); ok {
		a.changeRequests.quiet = false
		a.loadChangeRequestDetail(item, force)
	}
}

func (a *app) loadChangeRequestDetail(item forge.ChangeRequest, force bool) {
	if a.session == nil {
		return
	}
	key := changeRequestKey(item)
	a.changeRequests.showDraftsOf(key)
	if !force && a.changeRequests.detailFor == key && (a.changeRequests.detailLoading || a.changeRequests.detail != nil) {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.detailErr = "This repository session cannot access hosting request details."
		return
	}
	reread := force && a.changeRequests.detailFor == key && a.changeRequests.detail != nil
	a.changeRequests.detailRereading = reread
	a.changeRequests.detailToken++
	token := a.changeRequests.detailToken
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cacheKey := a.changeRequestCacheScope() + key
	a.changeRequests.detailFor = key
	a.changeRequests.detailErr = ""
	a.changeRequests.news = nil
	if !reread {
		a.changeRequests.quiet = false
	}
	a.loadChangeRequestStanding(item, client, reread)
	if entry, ok := a.changeRequests.cache.details[cacheKey]; ok && !force && cacheFresh(entry.at) && entry.updated.Equal(item.UpdatedAt) {
		cached := entry.detail
		a.changeRequests.detail = &cached
		a.changeRequests.detailLoading = false
		return
	}
	if !reread {
		a.changeRequests.detail = nil
		a.changeRequests.detailLoading = true
	}
	a.changeRequests.detailErr = ""
	go func() {
		defer a.recoverBackground()
		detail, err := client.Get(ctx, item)
		a.updateChanged(func() bool {
			if token != a.changeRequests.detailToken || generation != a.generation || a.changeRequests.detailFor != key {
				return false
			}
			a.changeRequests.detailLoading = false
			a.changeRequests.detailRereading = false
			if err != nil && reread {
				a.notify("warning", tr("Could not reload the request"), safeError(forge.Explain(err)))
				return true
			}
			if err != nil {
				a.changeRequests.detailErr = safeError(forge.Explain(err))
				return true
			}
			a.showRequestDetail(item, detail)
			a.notifyUnreadParts(item, detail)
			return true
		})
	}()
}

func (a *app) beginChangeRequestMutation(mutation forge.Mutation) {
	item, ok := a.selectedChangeRequest()
	if !ok || a.session == nil || a.requestReadOnly() || a.changeRequests.mutationBusy {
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
	cacheKey := a.changeRequestCacheScope() + key
	client := forge.NewCLIClient(runner)
	writing := a.changeRequestWorkContext()
	cr := &a.changeRequests
	cr.showDraftsOf(key)
	cr.mutationBusy, cr.mutationErr = true, ""
	cr.quiet = mutation.Kind != forge.MutationResolve && mutation.Kind != forge.MutationApprove && mutation.Kind != forge.MutationWithdraw
	uploader := a.uploader()
	// It shows at once, and its box is free again.
	drafts := cr.draftsOf(key)
	var sent sentDraft
	if mutation.WasBody == "" {
		sent = drafts.take(mutation.Kind)
	}
	cr.setDraftsOf(key, drafts)
	before := cr.detail
	var expected *forge.Detail
	if before != nil && cr.detailFor == key {
		viewer, avatar := a.requestViewer(*before)
		if detail, ok := optimisticDetail(*before, mutation, viewer, avatar); ok {
			expected = &detail
			cr.detail = expected
		}
	}
	a.placeLineCommentBox()
	go func() {
		defer a.recoverBackground()
		err := a.draftFiles.post(writing, uploader, func(ctx context.Context) error { return client.Mutate(ctx, item, mutation) }, &mutation.Body)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return a.notifyLeftWrite("The request was not changed", requestNumberText(item)+" "+item.Title, err)
			}
			cr := &a.changeRequests
			cr.mutationBusy = false
			// The reader may have moved on to another request meanwhile.
			selected, selectedOK := a.selectedChangeRequest()
			shown := selectedOK && changeRequestKey(selected) == key
			drafts := cr.draftsOf(key)
			lost := forge.PostedWithoutFiles(err)
			if err != nil && !lost {
				if expected != nil && cr.detail == expected {
					cr.detail = before
				}
				cr.giveBack(key, &drafts, sent)
				drafts.err = safeError(err)
				cr.setDraftsOf(key, drafts)
				if shown {
					a.placeLineCommentBox()
				}
				// The page says it too, but it may be behind another one.
				a.notify("error", "The request was not changed", requestNumberText(item)+" "+item.Title+": "+drafts.err)
				return true
			}
			if lost {
				a.notify("error", "Posted, but its files were not added", safeError(err))
			} else if done := mutationDone(mutation); done != "" {
				a.notify("success", done, changeRequestKind(item.Provider)+" "+requestNumberText(item))
			}
			if !shown {
				// Going back to it reads what was just written.
				delete(cr.cache.details, cacheKey)
				return true
			}
			a.loadChangeRequestDetail(item, true)
			return true
		})
	}()
}

// mutationDone is the notice of a change that went through, and empty where the
// page itself shows it.
func mutationDone(mutation forge.Mutation) string {
	switch mutation.Kind {
	case forge.MutationComment, forge.MutationReply, forge.MutationLineComment:
		return "Comment posted"
	case forge.MutationEdit:
		return "Comment changed"
	case forge.MutationDelete:
		return "Comment deleted"
	case forge.MutationApprove:
		return "Request approved"
	case forge.MutationWithdraw:
		if mutation.Verdict == forge.VerdictChanges {
			return "Took back your request for changes"
		}
		return "Took back your approval"
	}
	return ""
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
	case forge.Gerrit:
		return "Gerrit"
	}
	return "GitHub"
}

func changeRequestKind(provider forge.Provider) string {
	switch provider {
	case forge.GitLab:
		return "MR"
	case forge.Gerrit:
		return "Change"
	}
	return "PR"
}
