package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Issues page: the project's issues beside the one being read.

const (
	issueDefaultListWidth = 380
)

var issueStateTabs = []struct {
	label  string
	filter forge.StateFilter
}{{"Open", forge.FilterOpen}, {"Closed", forge.FilterClosed}, {"All", forge.FilterAll}}

type issuesUIState struct {
	listWidth float32
	list      listState

	loaded, loading bool
	items           []forge.Issue
	skipped         []int  // of the list, those that could not be read, by number
	next            string // where the page after those listed begins; "" after the last
	loadingMore     bool
	moreErr         string
	err             string
	unsupported     bool
	selected        int
	filter          int
	search, applied string
	filters         issueFilterState
	readOnly        string // why the token writes no issues, as UI text; empty where it does
	token           uint64

	// counts are of the search countsFor; nil until the server said.
	counts      *forge.IssueCounts
	countsFor   *forge.IssueQuery
	countsToken uint64

	// detail is of the issue numbered detailFor. It stays on screen while
	// reading says it is being read again.
	detail      *forge.IssueDetail
	detailFor   int
	reading     bool
	detailErr   string
	detailToken uint64
	// checking is a look for what is new, checkedAt the last one, and news
	// what it found of the conversation on screen.
	checking      bool
	checkedAt     time.Time
	news          *forge.IssueDetail
	pageScroll    *ui.ScrollState
	paneScroll    *ui.ScrollState // of the header with the page, in a small window
	pageScrollFor int
	busy          string // the change being made, for the page to say
	writeErr      string
	comment       string
	// draftFor is the issue comment is being written to; drafts keeps those
	// of the others.
	draftFor int
	drafts   map[int]string
	// md holds the pictures loaded for the conversation on screen.
	md       *hostedReading
	creating bool // the new-issue dialog is open
	newTitle string
	newBody  string
	// newFields are the labels, assignees and milestone chosen for it.
	newFields [issueFieldCount][]pickItem
	// templates are the project's descriptions to begin an issue with, and
	// template the name of the one in use, which began as given.
	templates  []requestTemplate
	template   string
	given      string
	submitting bool
	createErr  string
	created    *forge.Issue // just made, and maybe not yet listed
	opening    int          // the issue being read to open it from a link

	workContext context.Context
	cancelWork  context.CancelFunc
}

func (a *app) resetIssues() {
	st := &a.issues
	if st.cancelWork != nil {
		st.cancelWork()
	}
	// The tokens carry on, so that a read still in flight is not taken for a
	// new one. The list may stay on screen, if the next rows come soon enough.
	*st = issuesUIState{listWidth: st.listWidth, list: st.list, token: st.token + 1, detailToken: st.detailToken + 1, selected: -1}
}

func (a *app) issueWorkContext() context.Context {
	st := &a.issues
	if st.workContext == nil {
		st.workContext, st.cancelWork = context.WithCancel(a.repositoryWork.Context())
	}
	return st.workContext
}

// issueClient is the repository's issue side, or nil where the session has no
// hosting server to ask.
func (a *app) issueClient() forge.IssueClient {
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return nil
	}
	return forge.NewIssueClient(runner)
}

// reloadIssuesAfterAccessChange drops what was read under the old access and
// reads the page again if it is showing.
func (a *app) reloadIssuesAfterAccessChange() {
	a.resetIssues()
	if a.session != nil && a.workspaceTab == sectionIssues {
		a.applyHostingAccess(a.session)
		a.loadIssues()
	}
}

// --- reading ---

// loadIssues reads the list the filter asks for.
func (a *app) loadIssues() {
	st := &a.issues
	if a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		st.loaded, st.err = true, tr(hostingNotAppliedMessage)
		return
	}
	client := a.issueClient()
	if client == nil {
		st.loaded, st.err = true, tr("This repository session cannot read hosting issues.")
		return
	}
	st.token++
	st.loadingMore, st.moreErr = false, ""
	token, generation, limit := st.token, a.generation, issuesAgain(len(st.items))
	query := a.issueQuery()
	st.loading, st.err, st.unsupported, st.checking = true, "", false, false
	a.countIssues(client, query)
	runner := a.session.(forgeCommandSession)
	ctx := a.issueWorkContext()
	a.loadIssueCapabilities(forge.NewCLIClient(runner))
	go func() {
		defer a.recoverBackground()
		page, err := client.ListIssuePage(ctx, query, "", limit)
		items := page.Items
		a.updateChanged(func() bool {
			st := &a.issues
			if token != st.token || generation != a.generation {
				return false
			}
			st.loading, st.loaded, st.checkedAt = false, true, time.Now()
			if err != nil {
				st.items, st.skipped, st.detail = nil, nil, nil
				st.unsupported = errors.Is(err, forge.ErrNoIssues)
				st.err = changeRequestErrorMessage(err)
				return true
			}
			chosen := 0
			if current, ok := a.selectedIssue(); ok {
				chosen = current.Number
			}
			if made := st.created; made != nil {
				chosen, st.created = made.Number, nil
				// A server's list may trail what it was just told.
				if !slices.ContainsFunc(items, func(i forge.Issue) bool { return i.Number == made.Number }) {
					items = append([]forge.Issue{*made}, items...)
				}
			}
			st.items, st.skipped, st.next = items, page.Skipped, page.Next
			st.selected = max(0, slices.IndexFunc(items, func(i forge.Issue) bool { return i.Number == chosen }))
			if len(items) == 0 {
				st.selected, st.detail = -1, nil
				return true
			}
			st.list.Choose(st.selected)
			a.loadIssueDetail(false)
			return true
		})
	}()
}

// issueCountKey is what a query's counts depend on: neither its tab nor its
// order changes them.
func issueCountKey(query forge.IssueQuery) *forge.IssueQuery {
	query.State, query.OrderBy, query.Sort = "", "", ""
	return &query
}

// countIssues asks how many issues each tab holds, once per search and filter.
func (a *app) countIssues(client forge.IssueClient, query forge.IssueQuery) {
	st := &a.issues
	key := issueCountKey(query)
	if st.countsFor != nil && *st.countsFor == *key {
		return
	}
	st.counts, st.countsFor = nil, key
	a.readIssueCounts(client, query)
}

func (a *app) readIssueCounts(client forge.IssueClient, query forge.IssueQuery) {
	st := &a.issues
	st.countsToken++
	token, generation := st.countsToken, a.generation
	ctx := a.issueWorkContext()
	go func() {
		defer a.recoverBackground()
		counts, err := client.CountIssues(ctx, query)
		a.updateChanged(func() bool {
			// Without them the tabs are just names.
			if token != a.issues.countsToken || generation != a.generation || err != nil {
				return false
			}
			a.issues.counts = &counts
			return true
		})
	}()
}

// recount moves an issue between the tabs' numbers, ahead of a server whose
// own count trails what it was just told.
func (a *app) recount(open, closed int) {
	if c := a.issues.counts; c != nil {
		moved := *c
		moved.Open, moved.Closed = max(moved.Open+open, 0), max(moved.Closed+closed, 0)
		a.issues.counts = &moved
	}
}

// issueTabLabel is a state tab's name, with its number when known.
func (a *app) issueTabLabel(state forge.StateFilter, name string) string {
	c := a.issues.counts
	if c == nil {
		return name
	}
	count, more := c.Open+c.Closed, c.MoreOpen || c.MoreClosed
	switch state {
	case forge.FilterOpen:
		count, more = c.Open, c.MoreOpen
	case forge.FilterClosed:
		count, more = c.Closed, c.MoreClosed
	}
	suffix := ""
	if more {
		suffix = "+"
	}
	return fmt.Sprintf("%s (%d%s)", name, count, suffix)
}

func (a *app) refreshIssues() {
	if a.issues.loading {
		return
	}
	a.issues.detailFor, a.issues.counts, a.issues.countsFor = 0, nil, nil
	a.issues.countsToken++
	a.loadIssues()
}

func (a *app) chooseIssueFilter() {
	st := &a.issues
	st.items, st.skipped, st.selected, st.detail, st.next, st.detailFor = nil, nil, -1, nil, "", 0
	st.applied = strings.TrimSpace(st.search)
	st.list.ScrollTo(0, s.Start)
	a.loadIssues()
}

func (a *app) loadMoreIssues() {
	st := &a.issues
	client := a.issueClient()
	if client == nil || !a.mayLoadMoreIssues() {
		return
	}
	query := a.issueQuery()
	token, generation, after := st.token, a.generation, st.next
	ctx := a.issueWorkContext()
	st.loadingMore = true
	go func() {
		defer a.recoverBackground()
		page, err := client.ListIssuePage(ctx, query, after, hostingNextPage)
		a.updateChanged(func() bool {
			st := &a.issues
			if token != st.token || generation != a.generation {
				return false
			}
			st.loadingMore = false
			if err != nil {
				st.moreErr = changeRequestErrorMessage(err)
				return true
			}
			listed := make(map[int]bool, len(st.items))
			for _, issue := range st.items {
				listed[issue.Number] = true
			}
			items := slices.Clone(st.items)
			for _, issue := range page.Items {
				if !listed[issue.Number] {
					items = append(items, issue)
				}
			}
			st.items, st.skipped, st.next = items, forge.JoinSkipped(st.skipped, page.Skipped), page.Next
			return true
		})
	}()
}

func (a *app) mayLoadMoreIssues() bool {
	st := &a.issues
	return a.session != nil && st.loaded && !st.loading && !st.loadingMore && st.next != "" && st.moreErr == ""
}

// loadIssueCapabilities reads what the credentials allow, which the list does
// not wait for.
func (a *app) loadIssueCapabilities(client forge.Client) {
	ctx, generation := a.issueWorkContext(), a.generation
	answer := readCapabilities(ctx, client)
	go func() {
		defer a.recoverBackground()
		caps := <-answer
		a.updateChanged(func() bool {
			st := &a.issues
			if generation != a.generation || ctx.Err() != nil || st.readOnly == caps.Issues {
				return false
			}
			st.readOnly = caps.Issues
			return true
		})
	}()
}

func (a *app) selectedIssue() (forge.Issue, bool) {
	st := &a.issues
	if st.selected < 0 || st.selected >= len(st.items) {
		return forge.Issue{}, false
	}
	return st.items[st.selected], true
}

func (a *app) chooseIssueRow(index int) {
	if a.issues.selected != index {
		a.issues.selected = index
		a.loadIssueDetail(false)
	}
}

// loadIssueDetail reads the chosen issue's conversation. again re-reads the
// one on screen, which stays there meanwhile.
func (a *app) loadIssueDetail(again bool) {
	st := &a.issues
	issue, ok := a.selectedIssue()
	client := a.issueClient()
	if !ok || client == nil || (!again && st.detailFor == issue.Number && (st.reading || st.detail != nil)) {
		return
	}
	if st.detailFor != issue.Number {
		st.detail, st.news, st.writeErr = nil, nil, ""
	}
	if st.draftFor != issue.Number {
		if st.drafts == nil {
			st.drafts = map[int]string{}
		}
		st.drafts[st.draftFor] = st.comment
		st.draftFor, st.comment = issue.Number, st.drafts[issue.Number]
	}
	st.detailFor, st.reading, st.detailErr = issue.Number, true, ""
	st.detailToken++
	token, generation := st.detailToken, a.generation
	ctx := a.issueWorkContext()
	go func() {
		defer a.recoverBackground()
		detail, err := client.GetIssue(ctx, issue)
		a.updateChanged(func() bool {
			st := &a.issues
			if token != st.detailToken || generation != a.generation {
				return false
			}
			st.reading, st.busy = false, ""
			if err != nil {
				st.detailErr = safeError(forge.Explain(err))
				return true
			}
			a.showIssueDetail(detail)
			return true
		})
	}()
}

// --- writing ---

func (a *app) canWriteIssues() bool { return a.issues.readOnly == "" && a.canWriteToHost() }

// issueChange is one change to an issue.
type issueChange struct {
	saying, done string
	run          func(context.Context, forge.IssueClient, forge.Issue) error
	expect       func([]forge.Discussion, forge.IssueDetail) []forge.Discussion
	// expectBody is the description it will have, where that is changed.
	expectBody string
	after      func()
	failed     func(error)
}

// changeIssue runs one change and reads the issue again. saying is what the
// page shows meanwhile, done the notice afterwards.
// expect is what the conversation will be, shown meanwhile in place of saying;
// after runs once the server has it, failed when it refused.
func (a *app) changeIssue(change issueChange) {
	st := &a.issues
	issue, ok := a.selectedIssue()
	client := a.issueClient()
	if !ok || client == nil || st.busy != "" || !a.canWriteIssues() {
		return
	}
	st.busy, st.writeErr = change.saying, ""
	before := st.detail
	var expected *forge.IssueDetail
	if (change.expect != nil || change.expectBody != "") && before != nil && before.Issue.Number == issue.Number {
		detail := *before
		if change.expect != nil {
			detail.Comments = change.expect(slices.Clone(detail.Comments), detail)
		}
		if change.expectBody != "" {
			detail.Issue.Body = change.expectBody
		}
		expected = &detail
		st.detail = expected
	}
	generation := a.generation
	page := a.issueWorkContext()
	go func() {
		defer a.recoverBackground()
		err := change.run(page, client, issue)
		a.updateChanged(func() bool {
			if generation != a.generation {
				return a.notifyLeftWrite("The issue was not changed", fmt.Sprintf("#%d %s", issue.Number, issue.Title), err)
			}
			st := &a.issues
			current, ok := a.selectedIssue()
			shown := ok && current.Number == issue.Number
			lost := forge.PostedWithoutFiles(err)
			if err != nil && !lost {
				st.busy = ""
				if expected != nil && st.detail == expected {
					st.detail = before
				}
				if change.failed != nil {
					change.failed(err)
				}
				if shown {
					st.writeErr = safeError(err)
				}
				// The page says it too, but it may be behind another one.
				a.notify("error", "The issue was not changed", fmt.Sprintf("#%d %s: %s", issue.Number, issue.Title, safeError(err)))
				return true
			}
			if lost {
				a.notify("error", "Posted, but its files were not added", safeError(err))
			} else {
				a.notify("success", change.done, fmt.Sprintf("#%d %s", issue.Number, issue.Title))
			}
			if change.after != nil {
				change.after()
			}
			if !shown {
				st.busy = ""
				return true
			}
			a.loadIssueDetail(true)
			return true
		})
	}()
}

func (a *app) postIssueComment() {
	st := &a.issues
	written := st.comment
	body := strings.TrimSpace(written)
	if _, ok := a.selectedIssue(); body == "" || st.busy != "" || !ok || !a.canWriteIssues() {
		return
	}
	uploader := a.uploader()
	number := st.draftFor
	// The box is free for the next one, and has the text again if this fails.
	st.comment = ""
	a.changeIssue(issueChange{
		saying: "Posting the comment…", done: "Comment posted",
		run: func(ctx context.Context, c forge.IssueClient, issue forge.Issue) error {
			body := body
			return a.draftFiles.post(ctx, uploader, func(ctx context.Context) error { return c.CommentIssue(ctx, issue, body) }, &body)
		},
		expect: func(comments []forge.Discussion, detail forge.IssueDetail) []forge.Discussion {
			viewer := detail.Viewer
			if viewer == "" {
				viewer = tr("You")
			}
			return append(comments, forge.Discussion{ID: pendingComment, Author: viewer, AuthorAvatar: detail.ViewerAvatar,
				Body: body, CreatedAt: time.Now()})
		},
		failed: func(error) {
			back := func(now string) string {
				if strings.TrimSpace(now) == "" {
					return written
				}
				return written + "\n\n" + now
			}
			if a.issues.draftFor == number {
				a.issues.comment = back(a.issues.comment)
			} else {
				a.issues.drafts[number] = back(a.issues.drafts[number])
			}
		},
	})
}

func (a *app) confirmIssueState(issue forge.Issue) {
	open := issue.State == forge.StateClosed
	title, detail, done := "Close issue", "It can be opened again later.", "Closed the issue"
	if open {
		title, detail, done = "Reopen issue", "It is listed with the open issues again.", "Reopened the issue"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      fmt.Sprintf("#%d %s", issue.Number, issue.Title),
		detail:       detail,
		confirmLabel: title,
		destructive:  !open,
		run: func() {
			a.changeIssue(issueChange{
				saying: "Applying the change…", done: done,
				run: func(page context.Context, c forge.IssueClient, issue forge.Issue) error {
					ctx, cancel := hostingWriteContext(page, 0)
					defer cancel()
					return c.SetIssueOpen(ctx, issue, open)
				},
				after: func() {
					if open {
						a.recount(1, -1)
					} else {
						a.recount(-1, 1)
					}
				},
			})
		},
	})
}

func (a *app) confirmDeleteIssueComment(comment forge.Discussion) {
	excerpt, _, _ := strings.Cut(strings.TrimSpace(comment.Body), "\n")
	if runes := []rune(excerpt); len(runes) > 80 {
		excerpt = string(runes[:80]) + "…"
	}
	a.askConfirm(confirmRequest{
		title:        "Delete comment",
		message:      excerpt,
		detail:       "The comment is removed from the server. This cannot be undone.",
		confirmLabel: "Delete comment",
		destructive:  true,
		run: func() {
			a.changeIssue(issueChange{
				saying: "Deleting the comment…", done: "Comment deleted",
				run: func(page context.Context, c forge.IssueClient, issue forge.Issue) error {
					ctx, cancel := hostingWriteContext(page, 0)
					defer cancel()
					return c.DeleteIssueComment(ctx, issue, comment)
				},
				expect: func(comments []forge.Discussion, _ forge.IssueDetail) []forge.Discussion {
					return slices.DeleteFunc(comments, func(other forge.Discussion) bool { return other.CommentID == comment.CommentID })
				},
			})
		},
	})
}

func (a *app) openNewIssue() {
	if a.canWriteIssues() && a.issueClient() != nil {
		a.issues.creating, a.issues.createErr = true, ""
		a.readIssueTemplates()
	}
}

// readIssueTemplates reads the project's templates from its default branch, as
// it was last fetched.
func (a *app) readIssueTemplates() {
	provider, _, _ := a.newRequestProject()
	remote, ok := a.remoteNamed(a.requestRemoteName())
	if !ok || remote.DefaultBranch == "" {
		return
	}
	a.readTemplates(provider, "refs/remotes/"+remote.Name+"/"+remote.DefaultBranch, forge.IssueTemplates, func(templates []requestTemplate) bool {
		st := &a.issues
		st.templates = templates
		// Only a project's one template is meant for every issue.
		if st.template == "" && st.newBody == "" && len(templates) > 0 && slices.Contains([]string{"issue_template", "default"}, strings.ToLower(templates[0].name)) {
			a.useIssueTemplate(templates[0].name)
		}
		return true
	})
}

func (a *app) useIssueTemplate(name string) {
	put := func() {
		st := &a.issues
		var chosen requestTemplate
		for _, template := range st.templates {
			if template.name == name {
				chosen = template
			}
		}
		before := requestTemplate{}
		for _, template := range st.templates {
			if template.name == st.template {
				before = template
			}
		}
		if st.newTitle == before.title {
			st.newTitle = chosen.title
		}
		st.template, st.newBody, st.given = name, chosen.text, chosen.text
	}
	if st := &a.issues; strings.TrimSpace(st.newBody) == "" || st.newBody == st.given {
		put()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Use another template", message: "Replace what you wrote in the description?",
		confirmLabel: "Replace", destructive: true, run: put,
	})
}

func (a *app) submitNewIssue() {
	st := &a.issues
	client := a.issueClient()
	title, body := strings.TrimSpace(st.newTitle), st.newBody
	if client == nil || st.submitting || title == "" || !a.canWriteIssues() {
		return
	}
	st.submitting, st.createErr = true, ""
	generation := a.generation
	page := a.issueWorkContext()
	uploader := a.uploader()
	fields := newIssueChange(st.newFields)
	go func() {
		defer a.recoverBackground()
		var created forge.Issue
		err := a.draftFiles.post(page, uploader, func(ctx context.Context) (err error) {
			created, err = client.CreateIssue(ctx, title, body)
			return err
		}, &body)
		lost := forge.PostedWithoutFiles(err)
		var unset error
		if err == nil || lost {
			ctx, cancel := hostingWriteContext(page, 0)
			unset = client.EditIssue(ctx, created, fields)
			cancel()
		}
		a.updateChanged(func() bool {
			if unset != nil {
				a.notify("error", "Created, but not all its labels, assignees or milestone were set", fmt.Sprintf("#%d %s: %s", created.Number, created.Title, safeError(unset)))
			}
			if generation != a.generation {
				return a.notifyLeftWrite("The issue was not created", title, err) || unset != nil
			}
			st := &a.issues
			st.submitting = false
			if err != nil && !lost {
				st.createErr = safeError(err)
				a.notify("error", "The issue was not created", st.createErr)
				return true
			}
			st.creating, st.newTitle, st.newBody, st.template, st.given = false, "", "", "", ""
			st.newFields = [issueFieldCount][]pickItem{}
			st.filter, st.search, st.applied, st.filters.applied = 0, "", "", issueFilterValues{}
			st.created, st.detail, st.detailFor = &created, nil, 0
			// The new issue is listed without the search and the filters it may
			// not match.
			if st.countsFor != nil && *st.countsFor == (forge.IssueQuery{}) {
				a.recount(1, 0)
			}
			if lost {
				a.notify("error", "Created, but its files were not added", safeError(err))
			} else if unset == nil {
				a.notify("success", "Created the issue", fmt.Sprintf("#%d %s", created.Number, created.Title))
			}
			a.loadIssues()
			return true
		})
	}()
}

// issuesWebURL is the tracker's page, as one listed issue's address gives it.
func (a *app) issuesWebURL() string {
	for _, issue := range a.issues.items {
		if at := strings.LastIndex(issue.URL, "/"); at > 0 {
			return issue.URL[:at]
		}
	}
	return ""
}

func (a *app) issueMarkdownOptions(detail forge.IssueDetail) *hostedReading {
	images := a.commentImages(a.issueWorkContext(), detail.Issue.URL, detail.Images)
	return &hostedReading{onLink: a.markdownLinks(detail.Issue.URL), loadImage: images.load}
}
