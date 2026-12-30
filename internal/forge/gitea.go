package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Gitea and Forgejo pull requests come from the app's built-in Gitea client,
// which answers "api [--method METHOD] ENDPOINT [--body JSON]" requests
// relative to the server's /api/v1/. {repository} expands to
// repos/OWNER/NAME.
const giteaTool = "gitea"

// giteaPageSize is the most items a default Gitea or Forgejo server returns
// per page (MAX_RESPONSE_ITEMS).
const giteaPageSize = 50

// giteaDetailPages bounds paged reads in a request's detail.
const giteaDetailPages = 20

type giteaUser struct {
	Login     string `json:"login"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url"`
}

func (u giteaUser) person() Person {
	name := u.FullName
	if name == "" {
		name = u.Login
	}
	return Person{Username: u.Login, Name: name, Avatar: safeWebURL(u.AvatarURL)}
}

type giteaBranch struct {
	Label string `json:"label"`
	Ref   string `json:"ref"`
	SHA   string `json:"sha"`
	Repo  *struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
	} `json:"repo"`
}

// name is the branch. Once it is deleted, ref names the request's own copy of
// it, refs/pull/N/head, and only the label still has the name.
func (b giteaBranch) name() string {
	if strings.HasPrefix(b.Ref, "refs/pull/") && b.Label != "" {
		return b.Label
	}
	return b.Ref
}

type giteaLabel struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type giteaPull struct {
	Number             int          `json:"number"`
	Title              string       `json:"title"`
	Body               string       `json:"body"`
	State              string       `json:"state"`
	Draft              bool         `json:"draft"`
	HTMLURL            string       `json:"html_url"`
	User               giteaUser    `json:"user"`
	Assignees          []giteaUser  `json:"assignees"`
	RequestedReviewers []giteaUser  `json:"requested_reviewers"`
	Labels             []giteaLabel `json:"labels"`
	Milestone          *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Head      giteaBranch `json:"head"`
	Base      giteaBranch `json:"base"`
	MergeBase string      `json:"merge_base"`
	Merged    bool        `json:"merged"`
	Mergeable bool        `json:"mergeable"`
	Locked    bool        `json:"is_locked"`
	// MaintainerEdit lets who may write to the target push to a fork's branch.
	MaintainerEdit bool   `json:"allow_maintainer_edit"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	MergedAt       string `json:"merged_at"`
	ClosedAt       string `json:"closed_at"`
}

// giteaDraft reads the draft flag. Older servers have no "draft" field and
// mark drafts by a WIP title prefix only.
func giteaDraft(draft bool, title string) bool {
	title = strings.ToUpper(strings.TrimSpace(title))
	return draft || strings.HasPrefix(title, "WIP:") || strings.HasPrefix(title, "[WIP]")
}

func (p giteaPull) changeRequest() ChangeRequest {
	request := ChangeRequest{
		Provider: Gitea, Number: p.Number, Title: p.Title, State: normalizeState(p.State, p.Merged),
		Draft: giteaDraft(p.Draft, p.Title), URL: safeWebURL(p.HTMLURL),
		Author: p.User.Login, AuthorAvatar: safeWebURL(p.User.AvatarURL),
		SourceBranch: p.Head.name(), TargetBranch: p.Base.name(), CreatedAt: parseTime(p.CreatedAt), UpdatedAt: parseTime(p.UpdatedAt),
		EndedAt: endedTime(p.MergedAt, p.ClosedAt),
	}
	// A fork whose repository was deleted leaves head.repo empty.
	if p.Head.Repo == nil || p.Base.Repo != nil && !strings.EqualFold(p.Head.Repo.FullName, p.Base.Repo.FullName) {
		request.CrossRepo = true
		if p.Head.Repo != nil {
			request.SourceRepoURL = safeWebURL(p.Head.Repo.HTMLURL)
		}
	}
	for _, label := range p.Labels {
		request.addLabel(label.Name, label.Color, "")
	}
	return request
}

// ---------------------------------------------------------------- listing

func giteaStateValue(filter StateFilter) string {
	switch filter {
	case FilterOpen:
		return "open"
	case FilterMerged, FilterClosed:
		// The API has no merged state; merged requests are closed ones.
		return "closed"
	}
	return "all"
}

// giteaPullSort is the pulls listing's sort for a query, or "" for the
// server's default, newest first.
func giteaPullSort(query Query) string {
	field, direction := query.sortValues()
	switch {
	case field == SortCreated && direction == SortAscending:
		return "oldest"
	case field == SortCreated:
		return ""
	case direction == SortAscending:
		return "leastupdate"
	}
	return "recentupdate"
}

// giteaNeedsIssueSearch reports whether a query names a filter only the issue
// search can apply on the server: text, assignee, label or dates.
func giteaNeedsIssueSearch(query Query) bool {
	return strings.TrimSpace(query.Text) != "" || query.Assignee != "" || query.Label != "" ||
		query.UpdatedAfter != "" || query.UpdatedBefore != ""
}

// giteaKeep applies the filters neither listing can apply on the server.
func giteaKeep(request ChangeRequest, pull giteaPull, query Query, filter StateFilter) bool {
	switch filter {
	case FilterMerged:
		if request.State != StateMerged {
			return false
		}
	case FilterClosed:
		if request.State != StateClosed {
			return false
		}
	}
	if query.SourceBranch != "" && request.SourceBranch != query.SourceBranch {
		return false
	}
	if query.TargetBranch != "" && request.TargetBranch != query.TargetBranch {
		return false
	}
	if reviewer := strings.TrimPrefix(query.Reviewer, "@"); reviewer != "" &&
		!slices.ContainsFunc(pull.RequestedReviewers, func(u giteaUser) bool { return strings.EqualFold(u.Login, reviewer) }) {
		return false
	}
	switch query.Draft {
	case DraftOnly:
		return request.Draft
	case DraftExclude:
		return !request.Draft
	}
	return true
}

// giteaListPages bounds how many server pages one listing page may read
// while client-side filters drop requests.
const giteaListPages = 40

// giteaFiltersOnClient reports whether giteaKeep may drop requests the server
// returned, so a server page no longer maps onto a listing page.
func giteaFiltersOnClient(query Query, filter StateFilter) bool {
	return filter == FilterMerged || filter == FilterClosed || query.SourceBranch != "" || query.TargetBranch != "" ||
		strings.TrimPrefix(query.Reviewer, "@") != "" || query.Draft != DraftAny
}

// searchGitea lists one page of pull requests. The pulls listing filters by
// state and author on the server. Text, assignee, label and date filters go
// through the issue search, whose results are then read as pull requests.
// Branch, reviewer, draft and merged filters are applied on the client, so a
// filtered listing reads server pages from the start until it has filled the
// requested page, the way the gh listing reads up to its page.
func (c *cliClient) searchGitea(ctx context.Context, query Query, filter StateFilter, limit int) ([]ChangeRequest, error) {
	page := max(query.Page, 1)
	pageSize := min(limit, giteaPageSize)
	skip, want := (page-1)*limit, page*limit
	first, last := 1, giteaListPages
	if !giteaFiltersOnClient(query, filter) {
		first = skip/pageSize + 1
		skip -= (first - 1) * pageSize
		want -= (first - 1) * pageSize
		last = first + (want-skip+pageSize-1)/pageSize - 1
	}
	issueSearch := giteaNeedsIssueSearch(query)
	var items []ChangeRequest
	for serverPage := first; serverPage <= last && len(items) < want; serverPage++ {
		values := url.Values{}
		values.Set("state", giteaStateValue(filter))
		values.Set("limit", strconv.Itoa(pageSize))
		values.Set("page", strconv.Itoa(serverPage))
		var pulls []giteaPull
		var count int
		var err error
		if issueSearch {
			pulls, count, err = c.searchGiteaIssues(ctx, query, values)
		} else {
			if author := strings.TrimPrefix(strings.TrimSpace(query.Author), "@"); author != "" {
				values.Set("poster", author)
			}
			if sortValue := giteaPullSort(query); sortValue != "" {
				values.Set("sort", sortValue)
			}
			pulls, count, err = c.giteaPulls(ctx, "{repository}/pulls?"+values.Encode())
		}
		if err != nil {
			if giteaUnknownUser(err) {
				return nil, nil
			}
			return nil, err
		}
		for _, pull := range pulls {
			if request := pull.changeRequest(); giteaKeep(request, pull, query, filter) {
				items = append(items, request)
			}
		}
		if count < pageSize {
			break
		}
	}
	if skip >= len(items) {
		return nil, nil
	}
	return items[skip:min(want, len(items))], nil
}

// giteaUnknownUser reports the error Gitea and Forgejo return when an author
// or assignee filter names no existing user, such as a partly typed @name.
// They answer 400 or 404 with no error code, only this text. Forgejo has the
// same words, with a 401, for a token it does not know.
func giteaUnknownUser(err error) bool {
	return strings.Contains(err.Error(), "user does not exist") && !credentialsRejected(err)
}

// giteaPulls reads a page of the listing. count is how many the server sent.
func (c *cliClient) giteaPulls(ctx context.Context, endpoint string) (pulls []giteaPull, count int, err error) {
	data, err := c.api(ctx, giteaTool, endpoint)
	if err != nil {
		return nil, 0, err
	}
	pulls, count, err = decodeList[giteaPull](ctx, data)
	if err != nil {
		return nil, 0, fmt.Errorf("decode Gitea pull requests: %w", err)
	}
	return pulls, count, nil
}

// searchGiteaIssues runs the issue search for pull requests and reads each
// match as a pull request, since search results carry no branches. count is
// the number of search results, for paging.
func (c *cliClient) searchGiteaIssues(ctx context.Context, query Query, values url.Values) ([]giteaPull, int, error) {
	values.Set("type", "pulls")
	set := func(key, value string) {
		if value = strings.TrimSpace(value); value != "" {
			values.Set(key, value)
		}
	}
	set("q", query.Text)
	set("created_by", strings.TrimPrefix(query.Author, "@"))
	set("assigned_by", strings.TrimPrefix(query.Assignee, "@"))
	set("labels", query.Label)
	// Forgejo lists in this order; Gitea has the newest first at all times.
	values.Set("sort", cmp.Or(giteaPullSort(query), "latest"))
	from, to := query.updatedRange()
	if !from.IsZero() {
		values.Set("since", from.Format(time.RFC3339))
	}
	if !to.IsZero() {
		values.Set("before", to.Format(time.RFC3339))
	}
	data, err := c.api(ctx, giteaTool, "{repository}/issues?"+values.Encode())
	if err != nil {
		return nil, 0, err
	}
	type match struct {
		Number      int          `json:"number"`
		PullRequest *struct{}    `json:"pull_request"`
		Labels      []giteaLabel `json:"labels"`
	}
	issues, count, err := decodeList[match](ctx, data)
	if err != nil {
		return nil, 0, fmt.Errorf("decode Gitea search results: %w", err)
	}
	pulls := make([]giteaPull, 0, len(issues))
	for _, issue := range issues {
		var names []string
		for _, label := range issue.Labels {
			names = append(names, label.Name)
		}
		if !giteaHasLabels(names, query.Label) {
			return nil, 0, nil // the server does not know the label
		}
	}
	for _, issue := range issues {
		if issue.PullRequest == nil || issue.Number <= 0 {
			continue
		}
		pull, err := c.giteaPull(ctx, issue.Number)
		if misfit(err) {
			skippedOf(ctx).add(issue.Number)
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		pulls = append(pulls, pull)
	}
	return pulls, count, nil
}

func (c *cliClient) giteaPull(ctx context.Context, number int) (giteaPull, error) {
	var pull giteaPull
	data, err := c.api(ctx, giteaTool, fmt.Sprintf("{repository}/pulls/%d", number))
	if err != nil {
		return pull, err
	}
	if err := json.Unmarshal(data, &pull); err != nil {
		return pull, fmt.Errorf("decode Gitea pull request: %w", err)
	}
	return pull, nil
}

// ---------------------------------------------------------------- detail

type giteaFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
}

type giteaCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
			Date string `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Author *giteaUser `json:"author"`
}

type giteaComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	User      giteaUser `json:"user"`
	CreatedAt string    `json:"created_at"`
}

type giteaReview struct {
	ID          int64     `json:"id"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	User        giteaUser `json:"user"`
	SubmittedAt string    `json:"submitted_at"`
	Dismissed   bool      `json:"dismissed"`
	Comments    int       `json:"comments_count"`
}

// giteaReviewComment is a code comment. Position is the line in the new file,
// OriginalPosition the line in the old file; one of them is set.
type giteaReviewComment struct {
	ID               int64      `json:"id"`
	Body             string     `json:"body"`
	User             giteaUser  `json:"user"`
	Resolver         *giteaUser `json:"resolver"`
	Path             string     `json:"path"`
	Position         int        `json:"position"`
	OriginalPosition int        `json:"original_position"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
	ReviewID         int64      `json:"pull_request_review_id"`
	Hunk             string     `json:"diff_hunk"`
}

// target is the commented line and its text, ok where the comment came with the
// piece of diff that ends with that line. Forgejo gives Position as counted in
// the commit that wrote the line, before what the request inserts above it.
func (c giteaReviewComment) target() (line int, oldSide bool, text string, ok bool) {
	line = c.Position
	if line <= 0 && c.OriginalPosition > 0 {
		line, oldSide = c.OriginalPosition, true
	}
	last := diffLine{}
	for at := range diffLines(c.Hunk) {
		last = at
	}
	if oldSide && last.old > 0 {
		return line, true, last.text, last.old == line
	}
	if !oldSide && last.new > 0 {
		return last.new, false, last.text, true
	}
	return line, oldSide, "", false
}

// diffLine is one line of a patch, with 0 for the side it is not on, and how
// far each side has come at it.
type diffLine struct {
	old, new         int
	nextOld, nextNew int
	text             string
}

// diffLines lists the lines of a patch's hunks.
func diffLines(patch string) iter.Seq[diffLine] {
	return func(yield func(diffLine) bool) {
		old, new, inside := 0, 0, false
		for line := range strings.SplitSeq(strings.TrimSuffix(patch, "\n"), "\n") {
			if match := giteaHunkStart.FindStringSubmatch(line); match != nil {
				old, _ = strconv.Atoi(match[1])
				new, _ = strconv.Atoi(match[2])
				inside = true
				continue
			}
			if !inside || line == "" || line[0] == '\\' {
				continue
			}
			at := diffLine{old: old, new: new, nextOld: old, nextNew: new, text: strings.TrimSuffix(line[1:], "\r")}
			switch line[0] {
			case '+':
				at.old = 0
				new++
			case '-':
				at.new = 0
				old++
			case ' ':
				old++
				new++
			default:
				// The next file's header.
				inside = false
				continue
			}
			if !yield(at) {
				return
			}
		}
	}
}

// giteaOutdated says a push has changed or moved the commented line. The server
// knows, but tells only its own pages.
func giteaOutdated(comment giteaReviewComment, patches map[string]string) bool {
	line, oldSide, text, ok := comment.target()
	patch := patches[comment.Path]
	if !ok || patch == "" {
		return false
	}
	for at := range diffLines(patch) {
		if oldSide && at.old == line || !oldSide && at.new == line {
			return at.text != text
		}
	}
	return true
}

var giteaHunkStart = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)`)

// giteaPaged reads an endpoint page by page until a short page.
func (c *cliClient) giteaPaged(ctx context.Context, endpoint string, add func([]byte) (int, error)) error {
	separator := "?"
	if strings.Contains(endpoint, "?") {
		separator = "&"
	}
	for page := 1; page <= giteaDetailPages; page++ {
		data, err := c.api(ctx, giteaTool, fmt.Sprintf("%s%slimit=%d&page=%d", endpoint, separator, giteaPageSize, page))
		if err != nil {
			return err
		}
		count, err := add(data)
		if err != nil {
			return err
		}
		if count < giteaPageSize {
			return nil
		}
	}
	return nil
}

func decodeGiteaPage[T any](items *[]T) func([]byte) (int, error) {
	return func(data []byte) (int, error) {
		var page []T
		if err := json.Unmarshal(data, &page); err != nil {
			return 0, err
		}
		*items = append(*items, page...)
		return len(page), nil
	}
}

// decodeGiteaPart is decodeGiteaPage for a part of detail, which tells of what
// could not be read.
func decodeGiteaPart[T any](detail *Detail, part string, items *[]T) func([]byte) (int, error) {
	return func(data []byte) (int, error) {
		var page partialList[T]
		err := json.Unmarshal(data, &page)
		detail.miss(part, cmp.Or(err, page.missed()))
		*items = append(*items, page.items...)
		return page.total, nil
	}
}

func (c *cliClient) getGitea(ctx context.Context, number int) (Detail, error) {
	pull, err := c.giteaPull(ctx, number)
	detail := Detail{HeadSHA: pull.Head.SHA}
	if err := detail.missFields(err); err != nil {
		return Detail{}, fmt.Errorf("load Gitea pull request: %w", err)
	}
	mergeStatus := ""
	if err == nil {
		mergeStatus = giteaMergeStatus(pull)
	}
	base := fmt.Sprintf("{repository}/pulls/%d", number)
	var files []giteaFile
	if err := c.giteaPaged(ctx, base+"/files", decodeGiteaPart(&detail, PartChanges, &files)); err != nil {
		return Detail{}, fmt.Errorf("load Gitea changed files: %w", err)
	}
	// The issue comments endpoint ignores page and limit and answers with
	// every comment, so it is read once.
	data, err := c.api(ctx, giteaTool, fmt.Sprintf("{repository}/issues/%d/comments", number))
	if err != nil {
		return Detail{}, fmt.Errorf("load Gitea comments: %w", err)
	}
	comments, err := decodePart[giteaComment](data)
	detail.miss(PartDiscussions, err)
	var reviews []giteaReview
	if err := c.giteaPaged(ctx, base+"/reviews", decodeGiteaPart(&detail, PartDiscussions, &reviews)); err != nil {
		return Detail{}, fmt.Errorf("load Gitea reviews: %w", err)
	}
	var codeComments []giteaReviewComment
	for _, review := range reviews {
		if review.Comments == 0 {
			continue
		}
		data, err := c.api(ctx, giteaTool, fmt.Sprintf("%s/reviews/%d/comments", base, review.ID))
		if err != nil {
			return Detail{}, fmt.Errorf("load Gitea review comments: %w", err)
		}
		page, err := decodePart[giteaReviewComment](data)
		detail.miss(PartDiscussions, err)
		codeComments = append(codeComments, page...)
	}

	detail = Detail{
		State:       detailState(pull.State, pull.Merged),
		Description: pull.Body, MergeStatus: mergeStatus, Unread: detail.Unread,
		BaseSHA: pull.MergeBase, StartSHA: pull.MergeBase, HeadSHA: pull.Head.SHA,
		Side: giteaSidebar(pull, reviews, comments, codeComments),
	}
	if detail.BaseSHA == "" {
		detail.BaseSHA, detail.StartSHA = pull.Base.SHA, pull.Base.SHA
	}
	patches := map[string]string{}
	diff, diffErr := c.api(ctx, giteaTool, base+".diff")
	if diffErr == nil {
		patches = splitUnifiedDiff(string(diff))
	}
	detail.miss(PartChanges, diffErr)
	for _, file := range files {
		changed := ChangedFile{
			Path: file.Filename, PreviousPath: file.PreviousFilename, Status: giteaFileStatus(file.Status),
			Additions: file.Additions, Deletions: file.Deletions, Patch: patches[file.Filename],
		}
		// A file that was only renamed has no patch either.
		changed.Truncated = changed.Patch == "" && changed.Additions+changed.Deletions > 0
		detail.Files = append(detail.Files, changed)
	}
	var commits []giteaCommit
	if err := c.giteaPaged(ctx, base+"/commits?stat=false&verification=false&files=false", decodeGiteaPart(&detail, PartCommits, &commits)); err != nil {
		detail.miss(PartCommits, err)
	} else {
		// Gitea lists a pull request's commits newest first; the other
		// providers, and the commits tab, read oldest first.
		slices.Reverse(commits)
		for _, commit := range commits {
			author := commit.Commit.Author.Name
			if commit.Author != nil && commit.Author.Login != "" {
				author = commit.Author.Login
			}
			detail.Commits = append(detail.Commits, ReviewCommit{
				SHA: commit.SHA, Title: firstLine(commit.Commit.Message), Author: author,
				AuthoredAt: parseTime(commit.Commit.Author.Date),
			})
		}
	}
	for _, comment := range comments {
		detail.Discussions = append(detail.Discussions, Discussion{
			ID: strconv.FormatInt(comment.ID, 10), CommentID: strconv.FormatInt(comment.ID, 10),
			Kind: DiscussionGeneral, Author: comment.User.Login,
			AuthorAvatar: safeWebURL(comment.User.AvatarURL), Body: comment.Body, CreatedAt: parseTime(comment.CreatedAt),
		})
	}
	detail.Discussions = append(detail.Discussions, giteaReviewDiscussions(reviews)...)
	detail.Discussions = append(detail.Discussions, groupGiteaCodeComments(codeComments, patches, giteaCanResolve(ctx, c))...)
	if pull.Head.SHA != "" {
		data, err := c.api(ctx, giteaTool, "{repository}/commits/"+url.PathEscape(pull.Head.SHA)+"/status")
		if err == nil {
			detail.Checks, err = parseGiteaChecks(data, pull.HTMLURL)
			c.giteaCheckActions(ctx, pull.Head.SHA, detail.Checks)
		}
		detail.miss(PartChecks, err)
	}
	return detail, nil
}

func giteaMergeStatus(pull giteaPull) string {
	if pull.Merged || !strings.EqualFold(pull.State, "open") {
		return ""
	}
	if pull.Mergeable {
		return "Mergeable"
	}
	return "Has conflicts"
}

// giteaFileStatus maps added, deleted, changed, renamed and copied.
func giteaFileStatus(status string) string {
	switch strings.ToLower(status) {
	case "changed", "modified":
		return "Modified"
	case "removed", "deleted":
		return "Deleted"
	}
	return normalizeWords(status)
}

// giteaReviewState names a review the way the other providers' reviews read.
func giteaReviewState(state string) string {
	switch strings.ToUpper(state) {
	case "APPROVED":
		return "Approved"
	case "REQUEST_CHANGES":
		return "Changes requested"
	case "COMMENT":
		return "Commented"
	}
	return normalizeWords(state)
}

// giteaReviewDiscussions lists reviews that say something: a verdict or a
// body. A comment review without a body only carries code comments, which
// appear as their own threads; pending reviews and review requests are not
// reviews yet.
func giteaReviewDiscussions(reviews []giteaReview) []Discussion {
	var result []Discussion
	for _, review := range reviews {
		state := strings.ToUpper(review.State)
		if state == "PENDING" || state == "REQUEST_REVIEW" || state == "" {
			continue
		}
		if state == "COMMENT" && strings.TrimSpace(review.Body) == "" {
			continue
		}
		discussion := Discussion{
			ID: strconv.FormatInt(review.ID, 10), Kind: DiscussionReview, Author: review.User.Login,
			AuthorAvatar: safeWebURL(review.User.AvatarURL), Body: review.Body,
			State: giteaReviewState(state), CreatedAt: parseTime(review.SubmittedAt),
		}
		if review.Dismissed {
			discussion.State += " (dismissed)"
		}
		result = append(result, discussion)
	}
	return result
}

// groupGiteaCodeComments builds conversations the way Gitea shows them: all
// code comments on the same line of the same side of a file form one thread,
// whichever review they were posted in. The oldest comment is the root; its
// ID is what a resolve request names.
func groupGiteaCodeComments(comments []giteaReviewComment, patches map[string]string, resolvable bool) []Discussion {
	sorted := slices.Clone(comments)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := parseTime(sorted[i].CreatedAt), parseTime(sorted[j].CreatedAt)
		if !a.Equal(b) {
			return a.Before(b)
		}
		return sorted[i].ID < sorted[j].ID
	})
	type key struct {
		path    string
		line    int
		oldSide bool
	}
	index := map[key]int{}
	var threads []Discussion
	for _, comment := range sorted {
		line, oldSide, _, _ := comment.target()
		k := key{comment.Path, line, oldSide}
		position, ok := index[k]
		if !ok {
			id := strconv.FormatInt(comment.ID, 10)
			index[k] = len(threads)
			threads = append(threads, Discussion{
				ID: id, ReplyID: id, CommentID: id, ReviewID: strconv.FormatInt(comment.ReviewID, 10), Kind: DiscussionCode, Author: comment.User.Login,
				AuthorAvatar: safeWebURL(comment.User.AvatarURL), Body: comment.Body,
				CreatedAt: parseTime(comment.CreatedAt), Path: comment.Path, Line: line, OldSide: oldSide,
				Resolvable: resolvable, Outdated: giteaOutdated(comment, patches),
			})
			position = len(threads) - 1
		} else {
			threads[position].Replies = append(threads[position].Replies, Comment{
				ID: strconv.FormatInt(comment.ID, 10), ReviewID: strconv.FormatInt(comment.ReviewID, 10), Author: comment.User.Login,
				AuthorAvatar: safeWebURL(comment.User.AvatarURL), Body: comment.Body, CreatedAt: parseTime(comment.CreatedAt),
			})
		}
		if comment.Resolver != nil && comment.Resolver.Login != "" {
			threads[position].Resolved = true
			threads[position].ResolvedBy = comment.Resolver.Login
			threads[position].ResolvedAt = parseTime(comment.UpdatedAt)
		}
	}
	return threads
}

// giteaCanResolve reports whether the server resolves conversations through
// its API. Gitea does; Forgejo answers 405, so its threads are resolved on the
// website. Forgejo names itself in its version ("…+gitea-1.22.0").
func giteaCanResolve(ctx context.Context, c *cliClient) bool {
	version := giteaVersion(ctx, c)
	return version != "" && !isForgejo(version)
}

// giteaVersion is the server's version, "" where it does not say.
func giteaVersion(ctx context.Context, c *cliClient) string {
	data, err := c.api(ctx, giteaTool, "version")
	if err != nil {
		return ""
	}
	var version struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &version) != nil {
		return ""
	}
	return version.Version
}

func isForgejo(version string) bool {
	return strings.Contains(version, "+gitea-") || strings.Contains(strings.ToLower(version), "forgejo")
}

// giteaSidebar lists the people and labels Gitea gives with a pull request. A
// reviewer is approved when their latest verdict says so.
func giteaSidebar(pull giteaPull, reviews []giteaReview, comments []giteaComment, codeComments []giteaReviewComment) Sidebar {
	side := Sidebar{ApprovalsLeft: -1}
	if pull.Milestone != nil {
		side.Milestone = pull.Milestone.Title
	}
	for _, user := range pull.Assignees {
		side.Assignees = append(side.Assignees, user.person())
	}
	if len(pull.Labels) > 0 {
		side.Labels = map[string]LabelStyle{}
		for _, label := range pull.Labels {
			side.Labels[label.Name] = LabelStyle{Color: "#" + strings.TrimPrefix(label.Color, "#")}
		}
	}
	verdict := map[string]string{}
	asked := map[string]bool{}
	reviewers := map[string]giteaUser{}
	var order []string
	for _, review := range reviews {
		state := strings.ToUpper(review.State)
		// Asking someone is an entry too, which their answer comes after.
		if state != "PENDING" {
			asked[review.User.Login] = state == "REQUEST_REVIEW"
		}
		if review.Dismissed || (state != "APPROVED" && state != "REQUEST_CHANGES") {
			continue
		}
		if _, ok := reviewers[review.User.Login]; !ok {
			order = append(order, review.User.Login)
		}
		reviewers[review.User.Login] = review.User
		verdict[review.User.Login] = state
	}
	// Gitea 28 puts anyone who submitted a review into requested_reviewers,
	// the author too when they answer a thread. An author is never their own
	// reviewer.
	seen := map[string]bool{pull.User.Login: true}
	for _, user := range pull.RequestedReviewers {
		if seen[user.Login] {
			continue
		}
		seen[user.Login] = true
		side.Reviewers = append(side.Reviewers, giteaReviewer(user, verdict[user.Login], asked[user.Login]))
	}
	for _, login := range order {
		if !seen[login] {
			side.Reviewers = append(side.Reviewers, giteaReviewer(reviewers[login], verdict[login], false))
		}
	}
	sort.SliceStable(side.Reviewers, func(i, j int) bool { return side.Reviewers[i].Username < side.Reviewers[j].Username })
	people := map[string]bool{}
	add := func(user giteaUser) {
		if user.Login != "" && !people[user.Login] {
			people[user.Login] = true
			side.Participants = append(side.Participants, user.person())
		}
	}
	add(pull.User)
	for _, user := range pull.Assignees {
		add(user)
	}
	for _, user := range pull.RequestedReviewers {
		add(user)
	}
	for _, comment := range comments {
		add(comment.User)
	}
	for _, comment := range codeComments {
		add(comment.User)
	}
	for _, review := range reviews {
		add(review.User)
	}
	return side
}

func giteaReviewer(user giteaUser, verdict string, asked bool) Reviewer {
	return Reviewer{Person: user.person(), Requested: asked, Awaited: asked, Approved: verdict == "APPROVED", ChangesRequested: verdict == "REQUEST_CHANGES"}
}

// parseGiteaChecks maps a combined commit status. Each status state is
// pending, success, error, failure or warning.
//
// The address of the server's own Actions has no host in it, so it is read
// from that of the request.
func parseGiteaChecks(data []byte, page string) ([]Check, error) {
	var combined struct {
		Statuses partialList[struct {
			Context     string `json:"context"`
			Status      string `json:"status"`
			State       string `json:"state"`
			TargetURL   string `json:"target_url"`
			Description string `json:"description"`
		}] `json:"statuses"`
	}
	if err := json.Unmarshal(data, &combined); err != nil {
		return nil, fmt.Errorf("decode the checks: %w", err)
	}
	checks := make([]Check, 0, len(combined.Statuses.items))
	for _, status := range combined.Statuses.items {
		state := status.Status
		if state == "" {
			state = status.State
		}
		check := Check{Name: status.Context, App: "Gitea", URL: giteaTargetURL(status.TargetURL, page), Summary: status.Description}
		switch strings.ToLower(state) {
		case "pending":
			check.Status = "in_progress"
		case "success":
			check.Status, check.Conclusion = "completed", "success"
		case "failure", "error":
			check.Status, check.Conclusion = "completed", "failure"
		case "warning":
			check.Status, check.Conclusion = "completed", "neutral"
		default:
			check.Status, check.Conclusion = "completed", "neutral"
		}
		checks = append(checks, check)
	}
	return checks, combined.Statuses.missed()
}

func giteaTargetURL(target, page string) string {
	if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") {
		if parsed, err := url.Parse(page); err == nil && parsed.Host != "" {
			target = parsed.Scheme + "://" + parsed.Host + target
		}
	}
	return safeWebURL(target)
}

// ---------------------------------------------------------------- facets

func (c *cliClient) giteaFacets(ctx context.Context) (Facets, error) {
	var facets Facets
	var firstErr error
	var users []giteaUser
	if err := c.giteaPaged(ctx, "{repository}/assignees", decodeGiteaPage(&users)); err == nil {
		for _, user := range users {
			if name := strings.TrimSpace(user.Login); name != "" && !slices.Contains(facets.People, name) {
				facets.People = append(facets.People, name)
			}
		}
		slices.Sort(facets.People)
	} else {
		firstErr = err
	}
	var labels []giteaLabel
	if err := c.giteaPaged(ctx, "{repository}/labels", decodeGiteaPage(&labels)); err == nil {
		for _, label := range labels {
			if name := strings.TrimSpace(label.Name); name != "" && !slices.Contains(facets.Labels, name) {
				facets.Labels = append(facets.Labels, name)
			}
		}
		slices.Sort(facets.Labels)
	} else if firstErr == nil {
		firstErr = err
	}
	facets.Viewer = c.facetViewer(ctx, giteaTool)
	if len(facets.People) == 0 && len(facets.Labels) == 0 {
		return facets, firstErr
	}
	return facets, nil
}

// ---------------------------------------------------------------- mutations

type giteaReviewCommentInput struct {
	Path        string `json:"path"`
	Body        string `json:"body"`
	NewPosition int    `json:"new_position,omitempty"`
	OldPosition int    `json:"old_position,omitempty"`
}

type giteaReviewInput struct {
	Event    string                    `json:"event"`
	Body     string                    `json:"body"`
	CommitID string                    `json:"commit_id,omitempty"`
	Comments []giteaReviewCommentInput `json:"comments,omitempty"`
}

func giteaWrite(endpoint string, body any) ([]string, error) {
	args := []string{"api", "--method", "POST", endpoint}
	if body == nil {
		return args, nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return append(args, "--body", string(data)), nil
}

// deleteGiteaComment deletes one comment. Forgejo removes a comment on the
// diff only through its review; Gitea has no such address, and removes it as
// any other comment, which Forgejo answers without deleting.
func (c *cliClient) deleteGiteaComment(ctx context.Context, request ChangeRequest, comment Discussion) error {
	remove := func(endpoint string) error {
		_, err := c.runner.RunHostingCommand(ctx, giteaTool, []string{"api", "--method", "DELETE", endpoint})
		return err
	}
	if review, err := strconv.ParseInt(comment.ReviewID, 10, 64); comment.Kind == DiscussionCode && err == nil && review > 0 {
		err = remove(fmt.Sprintf("{repository}/pulls/%d/reviews/%d/comments/%s", request.Number, review, comment.CommentID))
		// A server without that address says it was not found, or, as
		// Gitea with the path half matching, that the method is not allowed.
		if err == nil || !strings.Contains(err.Error(), "(HTTP 404)") && !strings.Contains(err.Error(), "(HTTP 405)") {
			return err
		}
	}
	return remove("{repository}/issues/comments/" + comment.CommentID)
}

// giteaMutationArgs builds the request for one review action. A reply to a
// code conversation is a code comment on the same line, which Gitea and
// Forgejo both file into that conversation; the dedicated replies endpoint
// exists only on newer Gitea.
func giteaMutationArgs(request ChangeRequest, mutation Mutation) ([]string, error) {
	pulls := fmt.Sprintf("{repository}/pulls/%d", request.Number)
	comment := func() ([]string, error) {
		return giteaWrite(fmt.Sprintf("{repository}/issues/%d/comments", request.Number), map[string]string{"body": mutation.Body})
	}
	codeComment := func(path string, newLine, oldLine int, commit string) ([]string, error) {
		input := giteaReviewCommentInput{Path: path, Body: mutation.Body}
		if newLine > 0 {
			input.NewPosition = newLine
		} else {
			input.OldPosition = oldLine
		}
		return giteaWrite(pulls+"/reviews", giteaReviewInput{Event: "COMMENT", CommitID: commit, Comments: []giteaReviewCommentInput{input}})
	}
	switch mutation.Kind {
	case MutationComment:
		return comment()
	case MutationReply:
		discussion := mutation.Discussion
		if discussion.Kind != DiscussionCode {
			return comment()
		}
		if discussion.Path == "" || discussion.Line <= 0 {
			return nil, errors.New("Gitea conversation position is unknown")
		}
		if discussion.OldSide {
			return codeComment(discussion.Path, 0, discussion.Line, mutation.HeadSHA)
		}
		return codeComment(discussion.Path, discussion.Line, 0, mutation.HeadSHA)
	case MutationLineComment:
		line := mutation.Line
		if line.Path == "" || (line.OldLine <= 0 && line.NewLine <= 0) {
			return nil, errors.New("Gitea line comment position is incomplete")
		}
		commit := line.HeadSHA
		if commit == "" {
			commit = mutation.HeadSHA
		}
		return codeComment(line.Path, line.NewLine, line.OldLine, commit)
	case MutationApprove:
		return giteaWrite(pulls+"/reviews", giteaReviewInput{Event: "APPROVED", Body: mutation.Body, CommitID: mutation.HeadSHA})
	case MutationResolve:
		if mutation.Discussion.Kind != DiscussionCode || !mutation.Discussion.Resolvable {
			return nil, errors.New("Gitea conversation is not resolvable")
		}
		id, err := strconv.ParseInt(mutation.Discussion.ID, 10, 64)
		if err != nil || id <= 0 {
			return nil, errors.New("Gitea comment ID is invalid")
		}
		action := "resolve"
		if !mutation.Resolved {
			action = "unresolve"
		}
		return giteaWrite(fmt.Sprintf("{repository}/pulls/comments/%d/%s", id, action), nil)
	}
	return nil, fmt.Errorf("unsupported mutation %q", mutation.Kind)
}
