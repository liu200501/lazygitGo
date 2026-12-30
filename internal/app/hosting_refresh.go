package app

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Keeping the Pull Request and the Issues pages current. What the reader
// writes shows at once and is settled with the server's answer; what others
// do is read again when the page is returned to, and every so often while it
// is open. The list follows by itself. The conversation is replaced only when
// the reader has just come back, since doing so takes the caret from a box
// being written in; otherwise a line offers it.

// hostingSettleTime is how soon after coming to a page its conversation may
// still be replaced without asking.
const hostingSettleTime = 5 * time.Second

// pushedRequestPause lets the server take in a push before its request is
// read. A test makes it short.
var pushedRequestPause = 2 * time.Second

// checkHostingPage reads the page on screen again if it has grown old.
// returned says the reader has just come to it.
func (a *app) checkHostingPage(returned bool) {
	switch a.workspaceTab {
	case sectionPullRequests:
		a.checkChangeRequests(returned)
	case sectionIssues:
		a.checkIssues(returned)
	}
}

// newContentNotice offers what was read of a conversation since it was shown.
func newContentNotice(waiting func() bool, text string, show func()) {
	ui.Show(liveBool(waiting), func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(5, 6, 5, 12), s.NoShrink(true),
			s.BorderWidth(1), hostingRadius(), tintedChip(s.Palette.Accent, 0.10, 0.45)).Children(func() {
			ui.Icon(refreshIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(tr(text)).Style(s.Grow(1), s.MinWidth(0))
			navPrimaryButton(tr("Show")).Label(tr("Show new content")).OnClick(handler(show))
		})
	})
}

// --- requests ---

// requestNews is a reading of the request on screen that is not shown yet.
type requestNews struct {
	key    string
	item   forge.ChangeRequest
	detail forge.Detail
}

// requestDetailChanged compares what the page shows. The addresses of pictures
// are signed anew with every reading and do not count.
func requestDetailChanged(before, after forge.Detail) (changed, conversation bool) {
	conversation = before.Description != after.Description || before.HeadSHA != after.HeadSHA ||
		len(before.Commits) != len(after.Commits) || len(before.Files) != len(after.Files) ||
		discussionsChanged(before.Discussions, after.Discussions)
	side := func(d forge.Detail) forge.Sidebar { d.Side.Labels = nil; return d.Side }
	return conversation || unreadParts(before.Unread) != unreadParts(after.Unread) || before.MergeStatus != after.MergeStatus || !slices.Equal(before.Checks, after.Checks) ||
		!slices.Equal(before.Votes, after.Votes) || !reflect.DeepEqual(side(before), side(after)), conversation
}

func discussionsChanged(before, after []forge.Discussion) bool {
	return !slices.EqualFunc(before, after, func(x, y forge.Discussion) bool {
		return x.ID == y.ID && x.Body == y.Body && x.Resolved == y.Resolved && x.State == y.State && x.Outdated == y.Outdated &&
			slices.EqualFunc(x.Replies, y.Replies, func(m, n forge.Comment) bool { return m.ID == n.ID && m.Body == n.Body })
	})
}

// mergeListing puts the first page, just read, in front of the pages read
// before. byUpdate says the list is in order of the last change, newest first:
// a request that belongs on the first page and is not there has left the list.
func mergeListing(current, first []forge.ChangeRequest, pages int, byUpdate bool) []forge.ChangeRequest {
	if pages <= 1 || len(first) == 0 {
		return first
	}
	listed := make(map[string]bool, len(first))
	for _, item := range first {
		listed[changeRequestKey(item)] = true
	}
	oldest := first[len(first)-1].UpdatedAt
	merged := slices.Clone(first)
	for _, item := range current {
		if !listed[changeRequestKey(item)] && (!byUpdate || item.UpdatedAt.Before(oldest)) {
			merged = append(merged, item)
		}
	}
	return merged
}

func (cr *changeRequestsUIState) writing() bool {
	return strings.TrimSpace(cr.commentDraft+cr.replyDraft+cr.lineDraft) != "" || cr.replyFor != "" || cr.lineTarget != nil || cr.editFor != ""
}

func (a *app) checkChangeRequests(returned bool) {
	cr := &a.changeRequests
	if a.session == nil || a.hostingNotApplied() || !cr.loaded || cr.loading || cr.loadingMore || cr.checking || cr.mutationBusy ||
		cr.detailLoading || cr.err != "" || cr.shownKey == "" || cacheFresh(cr.checkedAt) {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	cr.checking = true
	started, pages := time.Now(), cr.page
	token, detailToken, generation := cr.token, cr.detailToken, a.generation
	query, current := cr.shownQuery, slices.Clone(cr.items)
	selected, chosen := a.selectedChangeRequest()
	shown := cr.detail
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		page, err := client.SearchPage(ctx, query, "", hostingFirstPage)
		first := page.Items
		if err == nil && len(page.Undecided) > 0 {
			// Those on screen have theirs, which must not go for a moment.
			decisions, readErr := client.ReviewDecisions(ctx, page.Undecided)
			if readErr != nil {
				decisions = make(map[int]string, len(current))
				for _, item := range current {
					decisions[item.Number] = item.ReviewDecision
				}
			}
			first, _ = withReviewDecisions(first, decisions)
		}
		var fresh []forge.ChangeRequest
		var detail forge.Detail
		read := false
		if err == nil {
			fresh = mergeListing(current, first, pages, query.OrderBy == forge.SortUpdated && query.Sort == forge.SortDescending)
			if chosen && shown != nil {
				at := slices.IndexFunc(fresh, func(item forge.ChangeRequest) bool {
					return changeRequestKey(item) == changeRequestKey(selected)
				})
				latest := selected
				if at >= 0 {
					latest = fresh[at]
				}
				if returned || at < 0 || !latest.UpdatedAt.Equal(selected.UpdatedAt) || checksRunning(shown.Checks) {
					detail, err = client.Get(ctx, latest)
					// One that misses more would take away what is on screen.
					read, err = err == nil && missingParts(detail) <= missingParts(*shown), nil
				}
			}
		}
		a.updateChanged(func() bool {
			cr := &a.changeRequests
			if token != cr.token || generation != a.generation {
				return false
			}
			cr.checking = false
			if ctx.Err() != nil {
				return false
			}
			cr.checkedAt = time.Now()
			// Not being able to look is not news; the next time may do better.
			if err != nil || pages != cr.page {
				return false
			}
			cr.skipped = freshSkipped(cr.skipped, page.Skipped, pages <= 1)
			a.showFreshListing(fresh, pages, page.Next)
			item, ok := a.selectedChangeRequest()
			if !ok || detailToken != cr.detailToken || cr.mutationBusy || cr.detail != shown {
				return true
			}
			if read {
				news := requestNews{key: changeRequestKey(item), item: item, detail: detail}
				changed, conversation := requestDetailChanged(*shown, detail)
				settled := returned && time.Since(started) < hostingSettleTime
				switch {
				case changed && !cr.writing() && (settled || !conversation):
					a.showRequestNews(news)
					return true
				case changed:
					cr.news = &news
				default:
					a.cacheRequestDetail(item, *shown)
				}
			}
			// Whether it can be merged changes with every check, unlisted.
			cr.quiet = true
			a.loadChangeRequestStanding(item, client, true)
			return true
		})
	}()
}

// freshSkipped is what a list leaves out once its beginning was read again:
// just that where it is all of the list, and otherwise what the rest left out
// too. Those without a number may be ones known, and are not counted again.
func freshSkipped(known, read []int, all bool) []int {
	if all {
		return read
	}
	return forge.JoinSkipped(known, slices.DeleteFunc(slices.Clone(read), func(number int) bool { return number == 0 }))
}

func checksRunning(checks []forge.Check) bool {
	return slices.ContainsFunc(checks, func(check forge.Check) bool { return check.Status != "completed" })
}

// showFreshListing replaces the list with one read just now, keeping the
// request being read chosen, even where it has left the list.
func (a *app) showFreshListing(fresh []forge.ChangeRequest, pages int, next string) {
	cr := &a.changeRequests
	if item, ok := a.selectedChangeRequest(); ok {
		at := slices.IndexFunc(fresh, func(other forge.ChangeRequest) bool { return changeRequestKey(other) == changeRequestKey(item) })
		if at < 0 {
			at = min(cr.selected, len(fresh))
			fresh = slices.Insert(slices.Clone(fresh), at, item)
		}
		cr.selected = at
	} else if len(fresh) > 0 {
		cr.selected = 0
	}
	if pages <= 1 {
		cr.next, cr.more = next, next != ""
	}
	cr.items = fresh
	a.storeChangeRequestListing(time.Now())
	a.loadChangeRequestCounts(cr.shownQuery)
	if cr.detailFor == "" {
		a.loadSelectedChangeRequestDetail(false)
	}
}

func (a *app) cacheRequestDetail(item forge.ChangeRequest, detail forge.Detail) {
	putBounded(&a.changeRequests.cache.details, a.changeRequestCacheScope()+changeRequestKey(item),
		changeRequestDetailEntry{detail: detail, updated: item.UpdatedAt, at: time.Now()},
		func(e changeRequestDetailEntry) time.Time { return e.at })
}

// showRequestNews puts a later reading of the request in its place.
func (a *app) showRequestNews(news requestNews) {
	cr := &a.changeRequests
	cr.news = nil
	item, ok := a.selectedChangeRequest()
	if !ok || changeRequestKey(item) != news.key {
		return
	}
	a.showRequestDetail(item, news.detail)
	if runner, ok := a.session.(forgeCommandSession); ok {
		cr.quiet = true
		a.loadChangeRequestStanding(item, forge.NewCLIClient(runner), true)
	}
}

// showRequestDetail shows what was read of the chosen request, and has its row
// say what the server said of its state.
func (a *app) showRequestDetail(item forge.ChangeRequest, detail forge.Detail) {
	cr := &a.changeRequests
	cr.detail, cr.news = &detail, nil
	cr.review.followLines(detail)
	if detail.State != "" && detail.State != item.State {
		items := slices.Clone(cr.items)
		if at := slices.IndexFunc(items, func(other forge.ChangeRequest) bool { return changeRequestKey(other) == changeRequestKey(item) }); at >= 0 {
			items[at].State, items[at].EndedAt = detail.State, time.Time{}
			item, cr.items = items[at], items
		}
	}
	a.cacheRequestDetail(item, detail)
}

// requestPushed reads the open request again once a push has reached the
// server, if it is of a branch that is here.
func (a *app) requestPushed() {
	cr := &a.changeRequests
	if !cr.loaded || a.session == nil {
		return
	}
	cr.checkedAt = time.Time{}
	clear(cr.cache.details)
	item, ok := a.selectedChangeRequest()
	if !ok || item.CrossRepo || item.SourceBranch == "" {
		return
	}
	mine := false
	for _, branch := range a.snapshot.Branches {
		mine = mine || branch.Name == item.SourceBranch || branch.UpstreamBranch == item.SourceBranch
	}
	if !mine {
		return
	}
	key, generation := changeRequestKey(item), a.generation
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		select {
		case <-ctx.Done():
			return
		case <-time.After(pushedRequestPause):
		}
		a.updateChanged(func() bool {
			item, ok := a.selectedChangeRequest()
			if generation != a.generation || !ok || changeRequestKey(item) != key || a.changeRequests.mutationBusy ||
				a.changeRequests.detail == nil {
				return false
			}
			a.loadChangeRequestDetail(item, true)
			return true
		})
	}()
}

// --- what the reader writes, before the server has it ---

// pendingComment is the id of a comment the server does not have yet.
const pendingComment = "\x00pending"

// optimisticDetail is the request as it will be once a mutation has gone
// through, or false for one whose outcome only the server knows.
func optimisticDetail(d forge.Detail, m forge.Mutation, viewer, avatar string) (forge.Detail, bool) {
	now := time.Now()
	if viewer == "" {
		viewer = tr("You")
	}
	d.Discussions = slices.Clone(d.Discussions)
	comment := forge.Discussion{ID: pendingComment, Kind: forge.DiscussionGeneral, Author: viewer, AuthorAvatar: avatar, Body: m.Body, CreatedAt: now}
	at := slices.IndexFunc(d.Discussions, func(other forge.Discussion) bool { return other.ID == m.Discussion.ID })
	switch m.Kind {
	case forge.MutationComment:
		d.Discussions = append(d.Discussions, comment)
		return d, true
	case forge.MutationLineComment:
		comment.Kind, comment.Path, comment.Line = forge.DiscussionCode, m.Line.Path, m.Line.NewLine
		if m.Line.NewLine == 0 {
			comment.Line, comment.OldSide = m.Line.OldLine, true
		}
		if m.Line.StartNewLine > 0 || m.Line.StartOldLine > 0 {
			comment.StartLine = m.Line.StartNewLine
			if comment.OldSide || comment.StartLine == 0 {
				comment.StartLine = m.Line.StartOldLine
			}
		}
		d.Discussions = append(d.Discussions, comment)
		return d, true
	case forge.MutationEdit:
		id := m.Discussion.CommentID
		for i := range d.Discussions {
			thread := &d.Discussions[i]
			if thread.CommentID == id {
				thread.Body = m.Body
				if m.WasBody == "" {
					thread.Suggestions = nil
				}
				return d, true
			}
			if r := slices.IndexFunc(thread.Replies, func(c forge.Comment) bool { return c.ID == id }); r >= 0 {
				thread.Replies = slices.Clone(thread.Replies)
				thread.Replies[r].Body = m.Body
				if m.WasBody == "" {
					thread.Replies[r].Suggestions = nil
				}
				return d, true
			}
		}
	case forge.MutationReply:
		if at < 0 {
			return d, false
		}
		thread := &d.Discussions[at]
		thread.Replies = append(slices.Clone(thread.Replies),
			forge.Comment{ID: pendingComment, Author: viewer, AuthorAvatar: avatar, Body: m.Body, CreatedAt: now})
		return d, true
	case forge.MutationResolve:
		if at < 0 {
			return d, false
		}
		thread := &d.Discussions[at]
		thread.Resolved, thread.ResolvedAt, thread.ResolvedBy = m.Resolved, now, viewer
		return d, true
	case forge.MutationDelete:
		id := m.Discussion.CommentID
		for i := range d.Discussions {
			thread := &d.Discussions[i]
			if thread.CommentID == id {
				if len(thread.Replies) > 0 {
					return d, false
				}
				d.Discussions = slices.Delete(d.Discussions, i, i+1)
				return d, true
			}
			if r := slices.IndexFunc(thread.Replies, func(c forge.Comment) bool { return c.ID == id }); r >= 0 {
				thread.Replies = slices.Delete(slices.Clone(thread.Replies), r, r+1)
				return d, true
			}
		}
	}
	return d, false
}

// sentDraft is the text a mutation took from its box.
type sentDraft struct {
	kind     forge.MutationKind
	text     string
	replyFor string
	target   *forge.LineTarget
	side     editor.DiffSide
}

// take empties the box mutation was written in.
func (d *requestDrafts) take(kind forge.MutationKind) sentDraft {
	sent := sentDraft{kind: kind}
	switch kind {
	case forge.MutationComment:
		sent.text, d.comment = d.comment, ""
	case forge.MutationReply:
		sent.text, sent.replyFor, d.reply, d.replyFor = d.reply, d.replyFor, "", ""
	case forge.MutationLineComment:
		sent.text, sent.target, sent.side, d.line, d.lineTarget = d.line, d.lineTarget, d.lineSide, "", nil
	case forge.MutationEdit:
		sent.text, sent.replyFor, d.edit, d.editFor = d.edit, d.editFor, "", ""
	}
	return sent
}

// giveBack returns the text of a mutation that failed to its box, before
// anything written there since. A box opened elsewhere meanwhile stays, and
// the text waits in its own.
func (cr *changeRequestsUIState) giveBack(request string, d *requestDrafts, sent sentDraft) {
	join := func(now string) string {
		if strings.TrimSpace(now) == "" {
			return sent.text
		}
		return sent.text + "\n\n" + now
	}
	wait := func(key string) {
		if cr.putAway == nil {
			cr.putAway = map[string]string{}
		}
		cr.putAway[key] = join(cr.putAway[key])
	}
	switch sent.kind {
	case forge.MutationComment:
		d.comment = join(d.comment)
	case forge.MutationReply:
		if d.replyFor != "" && d.replyFor != sent.replyFor {
			wait(replyDraftKey(request, sent.replyFor))
			return
		}
		d.reply, d.replyFor = join(d.reply), sent.replyFor
	case forge.MutationLineComment:
		if sent.target == nil {
			return
		}
		if d.lineTarget != nil && (*d.lineTarget != *sent.target || d.lineSide != sent.side) {
			wait(lineDraftKey(request, sent.target, sent.side))
			return
		}
		d.line, d.lineTarget, d.lineSide = join(d.line), sent.target, sent.side
	case forge.MutationEdit:
		if d.editFor == "" {
			d.edit, d.editFor = sent.text, sent.replyFor
		}
	}
}

// --- issues ---

func (a *app) checkIssues(returned bool) {
	st := &a.issues
	client := a.issueClient()
	if a.session == nil || client == nil || a.hostingNotApplied() || !st.loaded || st.loading || st.reading || st.checking ||
		st.busy != "" || st.err != "" || cacheFresh(st.checkedAt) {
		return
	}
	st.checking = true
	started := time.Now()
	token, detailToken, generation, current := st.token, st.detailToken, a.generation, slices.Clone(st.items)
	query, newestFirst := a.issueQuery(), a.issuesNewestFirst()
	selected, chosen := a.selectedIssue()
	shown := st.detail
	ctx := a.issueWorkContext()
	go func() {
		defer a.recoverBackground()
		page, err := client.ListIssuePage(ctx, query, "", issuesAgain(len(current)))
		items := page.Items
		var detail forge.IssueDetail
		read := false
		if err == nil && chosen && shown != nil {
			at := slices.IndexFunc(items, func(i forge.Issue) bool { return i.Number == selected.Number })
			if returned || at < 0 || !items[at].UpdatedAt.Equal(shown.Issue.UpdatedAt) {
				var readErr error
				detail, readErr = client.GetIssue(ctx, selected)
				read = readErr == nil
			}
		}
		a.updateChanged(func() bool {
			st := &a.issues
			if token != st.token || generation != a.generation {
				return false
			}
			st.checking = false
			if ctx.Err() != nil {
				return false
			}
			st.checkedAt = time.Now()
			if err != nil {
				return false
			}
			st.skipped = freshSkipped(st.skipped, page.Skipped, len(st.items) == len(current) && (len(current) <= len(items) || page.Next == ""))
			switch {
			case len(st.items) != len(current):
				// More were loaded meanwhile, after those just read.
				items, page.Next = laterIssues(items, st.items, newestFirst), st.next
			case len(current) > len(items) && page.Next != "":
				items, page.Next = laterIssues(items, current, newestFirst), st.next
			}
			a.showFreshIssues(items, page.Next)
			a.readIssueCounts(client, query)
			if !read || detailToken != st.detailToken || st.busy != "" || st.detail != shown {
				return true
			}
			if detail.Issue.State == shown.Issue.State && detail.Issue.Title == shown.Issue.Title && detail.Issue.Body == shown.Issue.Body &&
				unreadParts(detail.Unread) == unreadParts(shown.Unread) && sameIssueFields(detail.Issue, shown.Issue) && !discussionsChanged(shown.Comments, detail.Comments) {
				return true
			}
			if returned && time.Since(started) < hostingSettleTime && strings.TrimSpace(st.comment) == "" {
				a.showIssueDetail(detail)
			} else {
				st.news = &detail
			}
			return true
		})
	}()
}

// issuesAgain is how many issues to read again in the place of listed ones, as
// many as one page of a server holds.
func issuesAgain(listed int) int { return min(max(listed, hostingFirstPage), 100) }

// laterIssues puts issues just read in front of the listed ones that come after
// them. A list in order of the last change tells those by their times, and any
// other by their places.
func laterIssues(fresh, listed []forge.Issue, newestFirst bool) []forge.Issue {
	if len(fresh) == 0 {
		return listed
	}
	read := make(map[int]bool, len(fresh))
	for _, issue := range fresh {
		read[issue.Number] = true
	}
	oldest, merged := fresh[len(fresh)-1].UpdatedAt, slices.Clone(fresh)
	for i, issue := range listed {
		later := i >= len(fresh)
		if newestFirst {
			later = !issue.UpdatedAt.After(oldest)
		}
		if !read[issue.Number] && later {
			merged = append(merged, issue)
		}
	}
	return merged
}

// showFreshIssues replaces the list, keeping the issue being read chosen, even
// where it has left the list.
func (a *app) showFreshIssues(items []forge.Issue, next string) {
	st := &a.issues
	if issue, ok := a.selectedIssue(); ok {
		at := slices.IndexFunc(items, func(i forge.Issue) bool { return i.Number == issue.Number })
		if at < 0 {
			at = min(st.selected, len(items))
			items = slices.Insert(slices.Clone(items), at, issue)
		}
		st.selected = at
	} else if len(items) > 0 {
		st.selected = 0
	}
	st.items, st.next = items, next
	a.loadIssueDetail(false)
}

// showIssueDetail shows an issue as it was just read; its row says the same.
func (a *app) showIssueDetail(detail forge.IssueDetail) {
	st := &a.issues
	st.detail, st.news = &detail, nil
	// Another reading may sign its pictures again, and retries those that failed.
	st.md = a.issueMarkdownOptions(detail)
	if at := slices.IndexFunc(st.items, func(i forge.Issue) bool { return i.Number == detail.Issue.Number }); at >= 0 {
		st.items[at] = detail.Issue
	}
}
