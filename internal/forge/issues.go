package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Issue is one tracked issue of a hosting project.
type Issue struct {
	Provider     Provider
	Number       int
	Title        string
	Body         string
	State        State
	URL          string
	Author       string
	AuthorAvatar string
	Labels       []string
	LabelStyles  map[string]LabelStyle
	Assignees    []Person
	Milestone    string
	MilestoneID  string // as Milestone.ID; empty without one
	// Comments is how many comments people wrote.
	Comments  int
	CreatedAt time.Time
	UpdatedAt time.Time
	ClosedAt  time.Time
}

// IssueDetail is an issue with its conversation.
type IssueDetail struct {
	Issue Issue
	// Comments are oldest first; System marks the server's own events.
	Comments []Discussion
	// Viewer is the account the token belongs to; empty when unknown.
	Viewer       string
	ViewerAvatar string
	// Unread is as Detail's.
	Unread []UnreadPart
	// Images gives, for an image address in a body that only a signed-in
	// browser can open, one that opens without, for a few minutes.
	Images map[string]string
	// CanEdit says the account may change the description. It is only looked up
	// for a description with tasks, which is all it decides.
	CanEdit bool
}

// IssueCounts is how many issues are open and closed. A server that cannot
// count is read page by page, and More says that gave up.
type IssueCounts struct {
	Open, Closed         int
	MoreOpen, MoreClosed bool
}

// IssueClient reads and changes the issues of the repository's project.
type IssueClient interface {
	// ListIssues returns up to limit issues, and whether there are more.
	ListIssues(ctx context.Context, query IssueQuery, limit int) ([]Issue, bool, error)
	ListIssuePage(ctx context.Context, query IssueQuery, after string, limit int) (IssuePage, error)
	// CountIssues counts the issues a query finds in each state, whichever it
	// asks for itself.
	CountIssues(ctx context.Context, query IssueQuery) (IssueCounts, error)
	// IssueSorts are the orders the server can list its issues in, and none
	// where it has one order alone.
	IssueSorts(ctx context.Context) []SortField
	GetIssue(ctx context.Context, issue Issue) (IssueDetail, error)
	CommentIssue(ctx context.Context, issue Issue, body string) error
	DeleteIssueComment(ctx context.Context, issue Issue, comment Discussion) error
	// EditIssueBody and EditIssueComment give a text that is on the server
	// another wording. They refuse when it is no longer the one given.
	EditIssueBody(ctx context.Context, issue Issue, body string) error
	EditIssueComment(ctx context.Context, issue Issue, comment Discussion, body string) error
	// SetIssueOpen closes the issue or opens it again.
	SetIssueOpen(ctx context.Context, issue Issue, open bool) error
	CreateIssue(ctx context.Context, title, body string) (Issue, error)
	IssueEditor
}

// HasIssues says the app can read a provider's issues. Bitbucket Cloud removed
// its tracker in 2026, and neither Bitbucket Data Center nor Gerrit has one.
func HasIssues(provider Provider) bool {
	return provider == GitHub || provider == GitLab || provider == Gitea
}

// NewIssueClient returns the issue side of the repository's hosting server.
func NewIssueClient(runner CommandRunner) IssueClient { return &cliClient{runner: runner} }

// issuePages bounds how many pages one list reads.
const issuePages = 10

const issuePageSize = 50

// ErrNoIssues is the answer for a hosting service without an issue tracker.
var ErrNoIssues = errors.New("this hosting service has no issue tracker")

// issueTool is the hosting tool, for the providers that track issues.
func (c *cliClient) issueTool(ctx context.Context) (string, error) {
	if c == nil || c.runner == nil {
		return "", errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	if tool != "gh" && tool != "glab" && tool != giteaTool {
		return "", ErrNoIssues
	}
	return tool, nil
}

func (c *cliClient) issueToolFor(ctx context.Context, issue Issue) (string, error) {
	if issue.Number <= 0 {
		return "", errors.New("issue number is required")
	}
	tool, err := c.issueTool(ctx)
	if err == nil && !providerMatchesTool(issue.Provider, tool) {
		err = errors.New("the issue's provider does not match the repository")
	}
	return tool, err
}

func issueBase(tool string) string {
	switch tool {
	case "gh":
		return "repos/{owner}/{repo}/issues"
	case "glab":
		return "projects/:fullpath/issues"
	}
	return "{repository}/issues"
}

// --- wire shapes ---

type githubIssue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	HTMLURL     string          `json:"html_url"`
	User        githubUser      `json:"user"`
	Assignees   []githubUser    `json:"assignees"`
	Comments    int             `json:"comments"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	ClosedAt    string          `json:"closed_at"`
	PullRequest json.RawMessage `json:"pull_request"`
	Labels      []giteaLabel    `json:"labels"`
	Milestone   *issueMilestone `json:"milestone"`
}

type issueMilestone struct {
	ID     int64  `json:"id"`
	Number int64  `json:"number"`
	Title  string `json:"title"`
}

// key is what the provider asks for to name the milestone, or "".
func (m issueMilestone) key(provider Provider) string {
	id := m.ID
	if provider == GitHub {
		id = m.Number
	}
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

type gitlabIssue struct {
	IID         int             `json:"iid"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	State       string          `json:"state"`
	WebURL      string          `json:"web_url"`
	Author      gitlabUser      `json:"author"`
	Assignees   []gitlabUser    `json:"assignees"`
	Comments    int             `json:"user_notes_count"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	ClosedAt    string          `json:"closed_at"`
	Labels      []gitlabLabel   `json:"labels"`
	Milestone   *issueMilestone `json:"milestone"`
}

// gitlabLabel is a name, or with with_labels_details its colors too.
type gitlabLabel struct {
	Name      string `json:"name"`
	Color     string `json:"color"`
	TextColor string `json:"text_color"`
}

func (l *gitlabLabel) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &l.Name)
	}
	type shape gitlabLabel
	return json.Unmarshal(data, (*shape)(l))
}

type giteaIssue struct {
	Number    int             `json:"number"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	State     string          `json:"state"`
	HTMLURL   string          `json:"html_url"`
	User      giteaUser       `json:"user"`
	Assignees []giteaUser     `json:"assignees"`
	Comments  int             `json:"comments"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
	ClosedAt  string          `json:"closed_at"`
	Labels    []giteaLabel    `json:"labels"`
	Milestone *issueMilestone `json:"milestone"`
}

func issueState(state string) State {
	if strings.EqualFold(state, "closed") {
		return StateClosed
	}
	return StateOpen
}

// addLabels records names and, where the server gave one, their colors.
func (i *Issue) addLabel(name, color, textColor string) {
	i.Labels = append(i.Labels, name)
	if color == "" {
		return
	}
	if i.LabelStyles == nil {
		i.LabelStyles = map[string]LabelStyle{}
	}
	i.LabelStyles[name] = LabelStyle{Color: "#" + strings.TrimPrefix(color, "#"), TextColor: textColor}
}

func (w githubIssue) issue() Issue {
	issue := Issue{
		Provider: GitHub, Number: w.Number, Title: w.Title, Body: w.Body, State: issueState(w.State), URL: safeWebURL(w.HTMLURL),
		Author: w.User.Login, AuthorAvatar: safeWebURL(w.User.AvatarURL), Comments: w.Comments,
		CreatedAt: parseTime(w.CreatedAt), UpdatedAt: parseTime(w.UpdatedAt), ClosedAt: parseTime(w.ClosedAt),
	}
	for _, user := range w.Assignees {
		issue.Assignees = append(issue.Assignees, user.person())
	}
	for _, label := range w.Labels {
		issue.addLabel(label.Name, label.Color, "")
	}
	if w.Milestone != nil {
		issue.Milestone, issue.MilestoneID = w.Milestone.Title, w.Milestone.key(issue.Provider)
	}
	return issue
}

func (w gitlabIssue) issue() Issue {
	issue := Issue{
		Provider: GitLab, Number: w.IID, Title: w.Title, Body: w.Description, State: issueState(w.State), URL: safeWebURL(w.WebURL),
		Author: w.Author.Username, AuthorAvatar: safeWebURL(w.Author.AvatarURL), Comments: w.Comments,
		CreatedAt: parseTime(w.CreatedAt), UpdatedAt: parseTime(w.UpdatedAt), ClosedAt: parseTime(w.ClosedAt),
	}
	for _, user := range w.Assignees {
		issue.Assignees = append(issue.Assignees, user.person())
	}
	for _, label := range w.Labels {
		issue.addLabel(label.Name, label.Color, label.TextColor)
	}
	if w.Milestone != nil {
		issue.Milestone, issue.MilestoneID = w.Milestone.Title, w.Milestone.key(issue.Provider)
	}
	return issue
}

func (w giteaIssue) issue() Issue {
	issue := Issue{
		Provider: Gitea, Number: w.Number, Title: w.Title, Body: w.Body, State: issueState(w.State), URL: safeWebURL(w.HTMLURL),
		Author: w.User.Login, AuthorAvatar: safeWebURL(w.User.AvatarURL), Comments: w.Comments,
		CreatedAt: parseTime(w.CreatedAt), UpdatedAt: parseTime(w.UpdatedAt), ClosedAt: parseTime(w.ClosedAt),
	}
	for _, user := range w.Assignees {
		issue.Assignees = append(issue.Assignees, user.person())
	}
	for _, label := range w.Labels {
		issue.addLabel(label.Name, label.Color, "")
	}
	if w.Milestone != nil {
		issue.Milestone, issue.MilestoneID = w.Milestone.Title, w.Milestone.key(issue.Provider)
	}
	return issue
}

// decodeIssues reads one page, leaving out the pull requests GitHub lists
// among the issues, and says how many entries the page held.
func decodeIssues(ctx context.Context, tool string, data []byte) ([]Issue, int, error) {
	var issues []Issue
	var count int
	var err error
	switch tool {
	case "gh":
		var page []githubIssue
		page, count, err = decodeList[githubIssue](ctx, data)
		for _, w := range page {
			if len(w.PullRequest) == 0 {
				issues = append(issues, w.issue())
			}
		}
	case "glab":
		var page []gitlabIssue
		page, count, err = decodeList[gitlabIssue](ctx, data)
		for _, w := range page {
			issues = append(issues, w.issue())
		}
	default:
		var page []giteaIssue
		page, count, err = decodeList[giteaIssue](ctx, data)
		for _, w := range page {
			issues = append(issues, w.issue())
		}
	}
	if err != nil {
		return nil, 0, fmt.Errorf("decode issues: %w", err)
	}
	return issues, count, nil
}

// decodeIssue also gives what could be read of an issue that is a misfit.
func decodeIssue(tool string, data []byte) (Issue, error) {
	var issue Issue
	var err error
	switch tool {
	case "gh":
		var w githubIssue
		err = json.Unmarshal(data, &w)
		issue = w.issue()
	case "glab":
		var w gitlabIssue
		err = json.Unmarshal(data, &w)
		issue = w.issue()
	default:
		var w giteaIssue
		err = json.Unmarshal(data, &w)
		issue = w.issue()
	}
	if err != nil {
		return issue, fmt.Errorf("decode issue: %w", err)
	}
	return issue, nil
}

func (c *cliClient) ListIssues(ctx context.Context, query IssueQuery, limit int) ([]Issue, bool, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return nil, false, err
	}
	var issues []Issue
	for page := 1; page <= issuePages; page++ {
		read, full, err := c.readIssuePage(ctx, tool, query, page, issuePageSize)
		if err != nil {
			return nil, false, err
		}
		issues = append(issues, read...)
		if len(issues) >= limit {
			return issues[:limit], full || len(issues) > limit, nil
		}
		if !full {
			return issues, false, nil
		}
	}
	return issues, true, nil
}

// readIssuePage reads one numbered page of a list, and says whether it was full,
// which is all there is to tell of another.
func (c *cliClient) readIssuePage(ctx context.Context, tool string, query IssueQuery, page, size int) ([]Issue, bool, error) {
	data, err := c.api(ctx, tool, issueListPath(tool, query, page, size))
	if err != nil && tool == giteaTool && (query.Author != "" || query.Assignee != "") && giteaUnknownUser(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("load issues: %w", err)
	}
	if tool == "gh" && query.narrowed() {
		var found struct {
			Items json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(data, &found); err != nil {
			return nil, false, fmt.Errorf("decode issues: %w", err)
		}
		data = found.Items
	}
	read, count, err := decodeIssues(ctx, tool, data)
	if err != nil {
		return nil, false, err
	}
	if tool == giteaTool && giteaIgnored(read, query) {
		return nil, false, nil
	}
	// A Gitea server may cap a page below what was asked for.
	return read, count >= size || tool == giteaTool && count > 0, nil
}

// issueCountLimit is how far a server without a count is read.
const issueCountLimit = 500

func (c *cliClient) CountIssues(ctx context.Context, query IssueQuery) (IssueCounts, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return IssueCounts{}, err
	}
	var counts IssueCounts
	switch tool {
	case "gh":
		for state, into := range map[StateFilter]*int{FilterOpen: &counts.Open, FilterClosed: &counts.Closed} {
			query.State = state
			data, err := c.api(ctx, tool, "search/issues?q=repo:{owner}/{repo}+"+url.QueryEscape(query.githubIssueSearch())+"&per_page=1")
			if err != nil {
				return IssueCounts{}, fmt.Errorf("count issues: %w", err)
			}
			var found struct {
				Total *int `json:"total_count"`
			}
			if err := json.Unmarshal(data, &found); err != nil || found.Total == nil {
				return IssueCounts{}, errors.New("count issues: the server did not say")
			}
			*into = *found.Total
		}
	case "glab":
		endpoint := "projects/:fullpath/issues_statistics"
		if values := query.gitlabValues(); len(values) > 0 {
			endpoint += "?" + values.Encode()
		}
		data, err := c.api(ctx, tool, endpoint)
		if err != nil {
			return IssueCounts{}, fmt.Errorf("count issues: %w", err)
		}
		var found struct {
			Statistics struct {
				Counts *struct {
					Opened int `json:"opened"`
					Closed int `json:"closed"`
				} `json:"counts"`
			} `json:"statistics"`
		}
		if err := json.Unmarshal(data, &found); err != nil || found.Statistics.Counts == nil {
			return IssueCounts{}, errors.New("count issues: the server did not say")
		}
		counts.Open, counts.Closed = found.Statistics.Counts.Opened, found.Statistics.Counts.Closed
	default:
		query.State = FilterOpen
		if counts.Open, counts.MoreOpen, err = c.countGiteaIssues(ctx, query); err != nil {
			return IssueCounts{}, err
		}
		query.State = FilterClosed
		if counts.Closed, counts.MoreClosed, err = c.countGiteaIssues(ctx, query); err != nil {
			return IssueCounts{}, err
		}
	}
	return counts, nil
}

// countGiteaIssues reads the total the server gives with a page of one issue. A
// server without it is read page by page, and more says that gave up.
func (c *cliClient) countGiteaIssues(ctx context.Context, query IssueQuery) (count int, more bool, err error) {
	output, err := c.runner.RunHostingCommand(ctx, giteaTool, []string{"api", "--include", issueListPath(giteaTool, query, 1, 1)})
	if err != nil {
		if (query.Author != "" || query.Assignee != "") && giteaUnknownUser(err) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("count issues: %w", err)
	}
	if total, ok := headerTotal(output); ok {
		_, body, _ := strings.Cut(output, "\n\n")
		var first []giteaIssue
		if err := json.Unmarshal([]byte(body), &first); err == nil {
			if len(first) > 0 && giteaIgnored([]Issue{first[0].issue()}, query) {
				total = 0
			}
			return total, false, nil
		}
	}
	issues, more, err := c.ListIssues(ctx, query, issueCountLimit)
	return len(issues), more, err
}

func (c *cliClient) GetIssue(ctx context.Context, issue Issue) (IssueDetail, error) {
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return IssueDetail{}, err
	}
	base := issueBase(tool) + "/" + strconv.Itoa(issue.Number)
	// GitHub renders a body with addresses for its attachments that need no
	// login, which a private project's are otherwise unreadable without.
	read1 := func(endpoint string) ([]byte, error) {
		if tool != "gh" {
			return c.api(ctx, tool, endpoint)
		}
		output, err := c.runner.RunHostingCommand(ctx, tool, append([]string{"api", endpoint}, githubRendered...))
		return []byte(output), err
	}
	data, err := read1(base)
	if err != nil {
		return IssueDetail{}, fmt.Errorf("load the issue: %w", err)
	}
	read, issueErr := decodeIssue(tool, data)
	if issueErr != nil && (!misfit(issueErr) || read.Number != issue.Number) {
		return IssueDetail{}, issueErr
	}
	// A single GitLab issue names its labels only; keep the listing's colors.
	if len(read.LabelStyles) == 0 {
		read.LabelStyles = issue.LabelStyles
	}
	detail := IssueDetail{Issue: read, Unread: addUnread(nil, PartDetails, issueErr)}
	if tool == "gh" {
		var rendered struct {
			BodyHTML string `json:"body_html"`
		}
		if json.Unmarshal(data, &rendered) == nil {
			detail.addImages(rendered.BodyHTML)
		}
	}
	var viewer struct {
		Login     string `json:"login"`
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
	}
	// Without it no comment is offered for deletion, which is all it decides.
	if data, err := c.api(ctx, tool, "user"); err == nil && json.Unmarshal(data, &viewer) == nil {
		detail.Viewer, detail.ViewerAvatar = viewer.Login, safeWebURL(viewer.AvatarURL)
		if tool == "glab" {
			detail.Viewer = viewer.Username
		}
	}
	detail.CanEdit = c.canEditIssueBody(ctx, tool, read, detail.Viewer)
	comments := base + "/comments?per_page=100"
	switch tool {
	case "glab":
		comments = base + "/notes?sort=asc&order_by=created_at&per_page=100"
	case giteaTool:
		comments = base + "/comments"
	}
	switch tool {
	case giteaTool:
		// Its answer holds every comment.
		data, err = read1(comments)
	case "gh":
		data, err = c.readPages(ctx, tool, comments, githubRendered...)
	default:
		data, err = c.readPages(ctx, tool, comments)
	}
	if err != nil {
		return IssueDetail{}, fmt.Errorf("load the issue's comments: %w", err)
	}
	switch tool {
	case "gh":
		var list []githubComment
		list, err = decodePart[githubComment](data)
		for _, comment := range list {
			detail.Comments = append(detail.Comments, githubDiscussion(comment))
		}
		var rendered []struct {
			BodyHTML string `json:"body_html"`
		}
		if json.Unmarshal(data, &rendered) == nil {
			for _, comment := range rendered {
				detail.addImages(comment.BodyHTML)
			}
		}
	case "glab":
		var list []gitlabNote
		list, err = decodePart[gitlabNote](data)
		for _, note := range list {
			detail.Comments = append(detail.Comments, gitlabComment(note))
		}
	default:
		var list []giteaComment
		list, err = decodePart[giteaComment](data)
		for _, comment := range list {
			id := strconv.FormatInt(comment.ID, 10)
			detail.Comments = append(detail.Comments, Discussion{
				ID: id, CommentID: id, Kind: DiscussionGeneral, Author: comment.User.Login,
				AuthorAvatar: safeWebURL(comment.User.AvatarURL), Body: comment.Body, CreatedAt: parseTime(comment.CreatedAt),
			})
		}
	}
	detail.Unread = addUnread(detail.Unread, PartDiscussions, err)
	return detail, nil
}

var (
	signedImage = regexp.MustCompile(`src="(https://private-user-images\.githubusercontent\.com/[^"]+)"`)
	assetID     = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
)

// addImages notes the signed addresses in a body GitHub rendered, under the
// address the body itself writes.
func (d *IssueDetail) addImages(rendered string) { addSignedImages(&d.Images, rendered) }

func addSignedImages(images *map[string]string, rendered string) {
	for _, match := range signedImage.FindAllStringSubmatch(rendered, -1) {
		signed := html.UnescapeString(match[1])
		path, _, _ := strings.Cut(signed, "?")
		if id := assetID.FindString(path); id != "" {
			if *images == nil {
				*images = map[string]string{}
			}
			(*images)["https://github.com/user-attachments/assets/"+id] = signed
		}
	}
}

// issueWrite sends one change and explains a refusal.
func (c *cliClient) issueWrite(ctx context.Context, tool string, args []string) (string, error) {
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	return output, c.explainWrite(ctx, toolProvider(tool), err)
}

// issueSend builds a write with the given fields, in the shape tool takes.
func issueSend(tool, method, endpoint string, fields [][2]string) ([]string, error) {
	if tool != giteaTool {
		return writeAPIFields(method, endpoint, fields), nil
	}
	body := map[string]string{}
	for _, field := range fields {
		body[field[0]] = field[1]
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return []string{"api", "--method", method, endpoint, "--body", string(data)}, nil
}

func (c *cliClient) send(ctx context.Context, tool, method, endpoint string, fields [][2]string) (string, error) {
	args, err := issueSend(tool, method, endpoint, fields)
	if err != nil {
		return "", err
	}
	return c.issueWrite(ctx, tool, args)
}

func (c *cliClient) CommentIssue(ctx context.Context, issue Issue, body string) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("comment body is required")
	}
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	endpoint := issueBase(tool) + "/" + strconv.Itoa(issue.Number) + "/comments"
	if tool == "glab" {
		endpoint = issueBase(tool) + "/" + strconv.Itoa(issue.Number) + "/notes"
	}
	output, err := c.send(ctx, tool, "POST", endpoint, [][2]string{{"body", body}})
	if err == nil && tool == giteaTool {
		err = c.attachGiteaComment(ctx, ChangeRequest{Provider: Gitea, Number: issue.Number}, DiscussionGeneral, output, body)
	}
	return err
}

// issueCommentPath is the address of one comment on an issue.
func issueCommentPath(tool string, number int, comment string) string {
	if tool == "glab" {
		return issueBase(tool) + "/" + strconv.Itoa(number) + "/notes/" + comment
	}
	return issueBase(tool) + "/comments/" + comment
}

func (c *cliClient) DeleteIssueComment(ctx context.Context, issue Issue, comment Discussion) error {
	if id, err := strconv.ParseInt(comment.CommentID, 10, 64); err != nil || id <= 0 {
		return errors.New("this comment cannot be deleted")
	}
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	_, err = c.issueWrite(ctx, tool, []string{"api", "--method", "DELETE", issueCommentPath(tool, issue.Number, comment.CommentID)})
	return err
}

func (c *cliClient) SetIssueOpen(ctx context.Context, issue Issue, open bool) error {
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	endpoint := issueBase(tool) + "/" + strconv.Itoa(issue.Number)
	method, field := "PATCH", [2]string{"state", "closed"}
	if open {
		field[1] = "open"
	}
	if tool == "glab" {
		method, field = "PUT", [2]string{"state_event", "close"}
		if open {
			field[1] = "reopen"
		}
	}
	_, err = c.send(ctx, tool, method, endpoint, [][2]string{field})
	return err
}

func (c *cliClient) CreateIssue(ctx context.Context, title, body string) (Issue, error) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if title == "" {
		return Issue{}, errors.New("a title is required")
	}
	tool, err := c.issueTool(ctx)
	if err != nil {
		return Issue{}, err
	}
	text := "body"
	if tool == "glab" {
		text = "description"
	}
	output, err := c.send(ctx, tool, "POST", issueBase(tool), [][2]string{{"title", title}, {text, body}})
	if err != nil {
		return Issue{}, err
	}
	issue, err := decodeIssue(tool, []byte(output))
	if err == nil && tool == giteaTool {
		if lost := c.attachGitea(ctx, "issues/"+strconv.Itoa(issue.Number), body); lost != nil {
			err = &FilesError{Posted: true, Err: lost}
		}
	}
	return issue, err
}
