package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Detail is the provider-neutral, read-only review document for one request.
// Provider-specific identities remain attached to discussions for later reply
// and resolve operations, but callers do not need to understand their shape.
type Detail struct {
	// State is where the request stands, or empty when the reading of the
	// detail does not say.
	State       State
	Description string
	MergeStatus string
	BaseSHA     string
	StartSHA    string
	HeadSHA     string
	// ChangeID is the provider's durable review identity when there is one.
	ChangeID string
	PatchSet int
	// Votes are named review scores, not CI checks or inferred approvals.
	Votes       []LabelVote
	Files       []ChangedFile
	Commits     []ReviewCommit
	Discussions []Discussion
	// LabelNames maps a GitLab label id to its name, for system notes that say
	// "added ~12 label".
	LabelNames map[int64]string
	// Side is the information GitLab and GitHub show beside a request.
	Side Sidebar
	// Checks are the CI runs on the request's head commit.
	Checks []Check
	// Images is as IssueDetail's.
	Images map[string]string
	// Unread are the parts that could not be read, which would otherwise look
	// as if the request had none.
	Unread []UnreadPart
}

// UnreadPart is a part of a request that could not be read, and why.
type UnreadPart struct {
	Part string
	Err  error
}

// The parts a request can be shown without.
const (
	PartDetails     = "Details"
	PartChecks      = "Checks"
	PartCommits     = "Commits"
	PartChanges     = "Changes"
	PartDiscussions = "Discussions"
)

// miss records that a part could not be read, or not all of it.
func (d *Detail) miss(part string, err error) { d.Unread = addUnread(d.Unread, part, err) }

// missFields records that some of the request's own fields could not be read. It
// fails where the request cannot be shown for it: without its head commit, a
// review or a merge could not say what it is of.
func (d *Detail) missFields(err error) error {
	if err != nil && (!misfit(err) || d.HeadSHA == "") {
		return err
	}
	d.miss(PartDetails, err)
	return nil
}

// Check is one CI run: its name, where it stands, and its page.
type Check struct {
	Name       string
	App        string
	Status     string // queued, in_progress or completed
	Conclusion string // success, failure, neutral, cancelled, skipped, ...
	URL        string
	Summary    string
	// Run and Job name it to the host's CI, where that is known; Actions says
	// what can be done with it there.
	Run, Job string
	Actions  CheckActions
}

// Person is a user of the hosting service.
type Person struct {
	// ID is the server's own key for them, where it asks for that and not for
	// the username.
	ID       string
	Username string
	Name     string
	Avatar   string
	// Team marks a group of people, which can be asked to review on GitHub.
	Team bool
}

// Key tells people of one server apart.
func (p Person) Key() string {
	switch {
	case p.Team:
		return "team\x00" + strings.ToLower(p.Username)
	case p.ID != "":
		return p.ID
	}
	return "@" + strings.ToLower(p.Username)
}

// Reviewer is a person asked to review, and what they answered last.
type Reviewer struct {
	Person
	Approved         bool
	ChangesRequested bool
	// Requested says they can be taken off again. Where a review that was
	// given stays, it is false for who gave one and was not asked since.
	Requested bool
	// Awaited says their answer is waited for: they gave none, or were asked
	// again since.
	Awaited bool
}

// LabelStyle is a label's colours as the service stores them ("#428bca").
type LabelStyle struct {
	Color     string
	TextColor string
}

// Sidebar is who and what a request involves. Every part is optional: a part
// the service or the token cannot give stays empty.
type Sidebar struct {
	Assignees    []Person
	Reviewers    []Reviewer
	Participants []Person
	Labels       map[string]LabelStyle
	Milestone    string
	// TimeSpent and TimeEstimate are human readable, such as "2h 30m".
	TimeSpent    string
	TimeEstimate string
	// ApprovalsLeft is how many approvals are still required; -1 when unknown.
	ApprovalsLeft int
}

type ChangedFile struct {
	Path         string
	PreviousPath string
	Status       string
	Additions    int
	Deletions    int
	Patch        string
	Truncated    bool
}

// LabelVote is a person's score on one provider-defined review label.
// Score carries the provider's formatted value, including a positive sign.
type LabelVote struct {
	Label  string
	Score  string
	Person Person
}

type ReviewCommit struct {
	SHA        string
	Title      string
	Author     string
	AuthoredAt time.Time
}

type Discussion struct {
	ID string
	// CommentID names the comment itself where it can be deleted, as ID names
	// the thread on some providers. ReviewID is the review it was posted in,
	// which Forgejo asks for.
	CommentID string
	ReviewID  string
	// PatchSet is the one the thread's last comment is on, where Gerrit takes
	// an answer.
	PatchSet  int
	ReplyID   string
	Kind      DiscussionKind
	Author    string
	Body      string
	State     string
	CreatedAt time.Time
	// AuthorAvatar is the picture's address, or empty when the provider gave none.
	AuthorAvatar string
	Resolved     bool
	Resolvable   bool
	System       bool
	Path         string
	Line         int
	// StartLine is the first line of a comment on several, or 0. It is counted
	// on the side Line is.
	StartLine int
	Outdated  bool
	// OldSide marks a Line number counted in the old version of the file.
	OldSide    bool
	ResolvedBy string
	ResolvedAt time.Time
	Replies    []Comment
	// Suggestions are the changes the first comment proposes.
	Suggestions []Suggestion
}

type DiscussionKind string

const (
	DiscussionGeneral DiscussionKind = "general"
	DiscussionReview  DiscussionKind = "review"
	DiscussionCode    DiscussionKind = "code"
	DiscussionThread  DiscussionKind = "thread"
)

type Comment struct {
	ID           string
	ReviewID     string
	AuthorAvatar string
	Author       string
	Body         string
	CreatedAt    time.Time
	Suggestions  []Suggestion
}

func (c *cliClient) Get(ctx context.Context, request ChangeRequest) (Detail, error) {
	if c == nil || c.runner == nil {
		return Detail{}, errors.New("forge command runner is unavailable")
	}
	if request.Number <= 0 {
		return Detail{}, errors.New("change request number is required")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return Detail{}, err
	}
	if !providerMatchesTool(request.Provider, tool) {
		return Detail{}, errors.New("change request provider does not match repository")
	}
	var detail Detail
	switch tool {
	case bitbucketCloudTool:
		detail, err = c.getBitbucketCloud(ctx, request.Number)
	case bitbucketServerTool:
		detail, err = c.getBitbucketServer(ctx, request.Number)
	case giteaTool:
		detail, err = c.getGitea(ctx, request.Number)
	case gerritTool:
		detail, err = c.getGerrit(ctx, request)
	case "gh":
		detail, err = c.getGitHub(ctx, request.Number)
	case "glab":
		detail, err = c.getGitLab(ctx, request.Number)
	default:
		return Detail{}, fmt.Errorf("unsupported hosting tool %q", tool)
	}
	if err != nil {
		return Detail{}, err
	}
	detail.findSuggestions()
	return detail, nil
}

func (c *cliClient) api(ctx context.Context, tool, endpoint string) ([]byte, error) {
	output, err := c.runner.RunHostingCommand(ctx, tool, []string{"api", endpoint})
	if err != nil {
		return nil, err
	}
	return []byte(output), nil
}

// readPages reads every page of a list and returns them as one JSON list. gh
// and glab follow the server's own links to the next page: a short page is not
// the last one, as GitLab leaves out what the reader may not see. glab prints
// the pages one after another, each a list of its own.
func (c *cliClient) readPages(ctx context.Context, tool, endpoint string, options ...string) ([]byte, error) {
	args := append(append([]string{"api", endpoint}, options...), "--paginate")
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	if err != nil {
		return nil, err
	}
	items := []json.RawMessage{}
	for pages := json.NewDecoder(strings.NewReader(output)); ; {
		var page []json.RawMessage
		if err := pages.Decode(&page); errors.Is(err, io.EOF) {
			return json.Marshal(items)
		} else if err != nil {
			return nil, err
		}
		items = append(items, page...)
	}
}

// githubRendered also asks for bodies rendered, which is where the signed
// addresses of a private repository's pictures are.
var githubRendered = []string{"-H", "Accept: application/vnd.github.full+json"}

type githubUser struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

func (u githubUser) person() Person {
	return Person{Username: u.Login, Name: u.Login, Avatar: safeWebURL(u.AvatarURL)}
}

type githubTeam struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func (t githubTeam) person() Person { return Person{Username: t.Slug, Name: t.Name, Team: true} }

func detailState(state string, merged bool) State {
	if state == "" && !merged {
		return ""
	}
	return normalizeState(state, merged)
}

type githubPull struct {
	User               githubUser   `json:"user"`
	Assignees          []githubUser `json:"assignees"`
	RequestedReviewers []githubUser `json:"requested_reviewers"`
	RequestedTeams     []githubTeam `json:"requested_teams"`
	Labels             []struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Body           string `json:"body"`
	MergeableState string `json:"mergeable_state"`
	State          string `json:"state"`
	Merged         bool   `json:"merged"`
	Base           struct {
		SHA string `json:"sha"`
	} `json:"base"`
	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

type githubFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Patch            string `json:"patch"`
}

type githubCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
			Date string `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
}

type githubComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	HTMLURL   string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Path         string `json:"path"`
	Line         *int   `json:"line"`
	OriginalLine *int   `json:"original_line"`
	// The first line of a comment on several.
	StartLine         *int   `json:"start_line"`
	OriginalStartLine *int   `json:"original_start_line"`
	StartSide         string `json:"start_side"`
	InReplyToID       int64  `json:"in_reply_to_id"`
	// Side is LEFT for a line of the old version.
	Side string `json:"side"`
}

type githubReview struct {
	ID          int64  `json:"id"`
	Body        string `json:"body"`
	State       string `json:"state"`
	SubmittedAt string `json:"submitted_at"`
	User        struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
}

const githubThreadsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){reviewThreads(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{id isResolved isOutdated viewerCanResolve viewerCanUnresolve comments(first:1){nodes{fullDatabaseId}}}}}}}`

type githubThreadsResponse struct {
	Data struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						ID                 string `json:"id"`
						IsResolved         bool   `json:"isResolved"`
						IsOutdated         bool   `json:"isOutdated"`
						ViewerCanResolve   bool   `json:"viewerCanResolve"`
						ViewerCanUnresolve bool   `json:"viewerCanUnresolve"`
						Comments           struct {
							Nodes []struct {
								FullDatabaseID string `json:"fullDatabaseId"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

func (c *cliClient) getGitHub(ctx context.Context, number int) (Detail, error) {
	base := fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", number)
	paths := []string{
		base,
		base + "/files?per_page=100",
		base + "/commits?per_page=100",
		fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments?per_page=100", number),
		base + "/comments?per_page=100",
		base + "/reviews?per_page=100",
	}
	// Read at once, as GitLab's are.
	responses := make([][]byte, len(paths))
	failures := make([]error, len(paths))
	var reading safego.Group
	for i, endpoint := range paths {
		// The files and the commits have no bodies to render.
		var options []string
		if i != 1 && i != 2 {
			options = githubRendered
		}
		reading.Go(func() {
			if i == 0 {
				var output string
				output, failures[i] = c.runner.RunHostingCommand(ctx, "gh", append([]string{"api", endpoint}, options...))
				responses[i] = []byte(output)
			} else {
				responses[i], failures[i] = c.readPages(ctx, "gh", endpoint, options...)
			}
		})
	}
	if err := reading.Wait(); err != nil {
		return Detail{}, err
	}
	for _, err := range failures {
		if err != nil {
			return Detail{}, fmt.Errorf("load GitHub pull request detail: %w", err)
		}
	}
	var pull githubPull
	pullErr := json.Unmarshal(responses[0], &pull)
	files, filesErr := decodePart[githubFile](responses[1])
	commits, commitsErr := decodePart[githubCommit](responses[2])
	comments, commentsErr := decodePart[githubComment](responses[3])
	reviewComments, reviewCommentsErr := decodePart[githubComment](responses[4])
	reviews, reviewsErr := decodePart[githubReview](responses[5])
	detail := Detail{State: detailState(pull.State, pull.Merged), Description: pull.Body, MergeStatus: normalizeWords(pull.MergeableState), BaseSHA: pull.Base.SHA, StartSHA: pull.Base.SHA, HeadSHA: pull.Head.SHA}
	if err := detail.missFields(pullErr); err != nil {
		return Detail{}, fmt.Errorf("decode GitHub pull request detail: %w", err)
	}
	detail.miss(PartChanges, filesErr)
	detail.miss(PartCommits, commitsErr)
	for _, err := range []error{commentsErr, reviewCommentsErr, reviewsErr} {
		detail.miss(PartDiscussions, err)
	}
	for _, file := range files {
		detail.Files = append(detail.Files, ChangedFile{
			Path: file.Filename, PreviousPath: file.PreviousFilename, Status: normalizeWords(file.Status),
			Additions: file.Additions, Deletions: file.Deletions, Patch: file.Patch,
			// A file that was only renamed has no patch either.
			Truncated: file.Patch == "" && file.Additions+file.Deletions > 0,
		})
	}
	for _, commit := range commits {
		author := commit.Author.Login
		if author == "" {
			author = commit.Commit.Author.Name
		}
		detail.Commits = append(detail.Commits, ReviewCommit{
			SHA: commit.SHA, Title: firstLine(commit.Commit.Message), Author: author,
			AuthoredAt: parseTime(commit.Commit.Author.Date),
		})
	}
	for _, comment := range comments {
		detail.Discussions = append(detail.Discussions, githubDiscussion(comment))
	}
	for _, i := range []int{0, 3, 4, 5} {
		addRenderedImages(&detail.Images, responses[i])
	}
	detail.Side = githubSidebar(pull, reviews, comments, reviewComments)
	if pull.Head.SHA != "" {
		data, err := c.api(ctx, "gh", "repos/{owner}/{repo}/commits/"+pull.Head.SHA+"/check-runs?per_page=100")
		if err == nil {
			detail.Checks, err = parseGitHubChecks(data)
		}
		detail.miss(PartChecks, err)
	}
	detail.Discussions = append(detail.Discussions, githubReviewDiscussions(reviews)...)
	codeDiscussions := groupGitHubReviewComments(reviewComments)
	if len(codeDiscussions) > 0 {
		c.identifyGitHubThreads(ctx, number, codeDiscussions)
	}
	detail.Discussions = append(detail.Discussions, codeDiscussions...)
	return detail, nil
}

// identifyGitHubThreads gives the code discussions their thread's identity and
// state. Without them they still read, but cannot be resolved.
func (c *cliClient) identifyGitHubThreads(ctx context.Context, number int, discussions []Discussion) {
	args := []string{
		"api", "graphql", "--field", "owner={owner}", "--field", "name={repo}",
		"--field", "number=" + strconv.Itoa(number), "--raw-field", "query=" + githubThreadsQuery,
	}
	after := ""
	for {
		page := args
		if after != "" {
			page = append(args[:len(args):len(args)], "--raw-field", "after="+after)
		}
		var threads githubThreadsResponse
		if c.run(ctx, "gh", page, &threads) != nil {
			return
		}
		applyGitHubThreadIdentity(discussions, threads)
		info := threads.Data.Repository.PullRequest.ReviewThreads.PageInfo
		if !info.HasNextPage || info.EndCursor == "" || info.EndCursor == after {
			return
		}
		after = info.EndCursor
	}
}

// githubSidebar lists the people and labels GitHub gives with a pull request. A
// reviewer is approved when their latest verdict says so.
func githubSidebar(pull githubPull, reviews []githubReview, comments, reviewComments []githubComment) Sidebar {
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
	latest := map[string]string{}
	avatars := map[string]string{}
	for _, review := range reviews {
		// A comment after a verdict leaves the verdict standing.
		switch state := strings.ToUpper(review.State); state {
		case "APPROVED", "CHANGES_REQUESTED", "DISMISSED":
			latest[review.User.Login] = state
		}
		avatars[review.User.Login] = review.User.AvatarURL
	}
	seen := map[string]bool{}
	for _, user := range pull.RequestedReviewers {
		// Asked again, they have yet to answer: the last verdict is still theirs.
		state := latest[user.Login]
		seen[user.Login] = true
		side.Reviewers = append(side.Reviewers, Reviewer{Person: user.person(), Requested: true, Awaited: true,
			Approved: state == "APPROVED", ChangesRequested: state == "CHANGES_REQUESTED"})
	}
	for _, team := range pull.RequestedTeams {
		side.Reviewers = append(side.Reviewers, Reviewer{Person: team.person(), Requested: true, Awaited: true})
	}
	for login, state := range latest {
		if !seen[login] {
			side.Reviewers = append(side.Reviewers, Reviewer{
				Person:   Person{Username: login, Name: login, Avatar: safeWebURL(avatars[login])},
				Approved: state == "APPROVED", ChangesRequested: state == "CHANGES_REQUESTED",
			})
		}
	}
	sort.SliceStable(side.Reviewers, func(i, j int) bool { return side.Reviewers[i].Username < side.Reviewers[j].Username })
	people := map[string]Person{}
	var order []string
	add := func(login, avatar string) {
		if login == "" {
			return
		}
		if _, ok := people[login]; !ok {
			people[login] = Person{Username: login, Name: login, Avatar: safeWebURL(avatar)}
			order = append(order, login)
		}
	}
	add(pull.User.Login, pull.User.AvatarURL)
	for _, user := range pull.Assignees {
		add(user.Login, user.AvatarURL)
	}
	for _, user := range pull.RequestedReviewers {
		add(user.Login, user.AvatarURL)
	}
	for _, comment := range comments {
		add(comment.User.Login, comment.User.AvatarURL)
	}
	for _, comment := range reviewComments {
		add(comment.User.Login, comment.User.AvatarURL)
	}
	for _, review := range reviews {
		add(review.User.Login, review.User.AvatarURL)
	}
	for _, login := range order {
		side.Participants = append(side.Participants, people[login])
	}
	return side
}

func applyGitHubThreadIdentity(discussions []Discussion, response githubThreadsResponse) {
	byComment := make(map[string]int, len(discussions))
	for i := range discussions {
		byComment[discussions[i].ID] = i
	}
	for _, thread := range response.Data.Repository.PullRequest.ReviewThreads.Nodes {
		if len(thread.Comments.Nodes) == 0 {
			continue
		}
		index, ok := byComment[thread.Comments.Nodes[0].FullDatabaseID]
		if !ok {
			continue
		}
		discussion := &discussions[index]
		discussion.ReplyID = discussion.ID
		discussion.ID = thread.ID
		discussion.Resolved = thread.IsResolved
		discussion.Outdated = thread.IsOutdated
		discussion.Resolvable = (!thread.IsResolved && thread.ViewerCanResolve) || (thread.IsResolved && thread.ViewerCanUnresolve)
	}
}

func githubDiscussion(comment githubComment) Discussion {
	line, start := 0, comment.StartLine
	if comment.Line != nil {
		line = *comment.Line
	} else if comment.OriginalLine != nil {
		line, start = *comment.OriginalLine, comment.OriginalStartLine
	}
	first := 0
	// A range may begin on the other side, whose numbers are not these.
	if start != nil && *start < line && (comment.StartSide == "" || comment.StartSide == comment.Side) {
		first = *start
	}
	return Discussion{
		ID: strconv.FormatInt(comment.ID, 10), CommentID: strconv.FormatInt(comment.ID, 10),
		Kind: DiscussionGeneral, Author: comment.User.Login, AuthorAvatar: safeWebURL(comment.User.AvatarURL), Body: comment.Body,
		CreatedAt: parseTime(comment.CreatedAt), Path: comment.Path, Line: line, StartLine: first,
		Outdated: comment.Path != "" && comment.Line == nil,
		OldSide:  comment.Side == "LEFT",
	}
}

func githubReviewDiscussions(reviews []githubReview) []Discussion {
	result := make([]Discussion, 0, len(reviews))
	for _, review := range reviews {
		if strings.TrimSpace(review.Body) == "" && strings.TrimSpace(review.State) == "" {
			continue
		}
		result = append(result, Discussion{
			ID: strconv.FormatInt(review.ID, 10), Kind: DiscussionReview, Author: review.User.Login, AuthorAvatar: safeWebURL(review.User.AvatarURL), Body: review.Body,
			State: normalizeWords(review.State), CreatedAt: parseTime(review.SubmittedAt),
		})
	}
	return result
}

func groupGitHubReviewComments(comments []githubComment) []Discussion {
	roots := make([]Discussion, 0, len(comments))
	rootIndex := make(map[int64]int, len(comments))
	for _, comment := range comments {
		if comment.InReplyToID != 0 {
			continue
		}
		rootIndex[comment.ID] = len(roots)
		root := githubDiscussion(comment)
		root.Kind = DiscussionCode
		root.ReplyID = root.ID
		roots = append(roots, root)
	}
	for _, comment := range comments {
		if comment.InReplyToID == 0 {
			continue
		}
		if index, ok := rootIndex[comment.InReplyToID]; ok {
			roots[index].Replies = append(roots[index].Replies, Comment{
				ID: strconv.FormatInt(comment.ID, 10), Author: comment.User.Login, AuthorAvatar: safeWebURL(comment.User.AvatarURL),
				Body: comment.Body, CreatedAt: parseTime(comment.CreatedAt),
			})
		}
	}
	return roots
}

type gitlabMergeRequest struct {
	State               string       `json:"state"`
	Description         string       `json:"description"`
	DetailedMergeStatus string       `json:"detailed_merge_status"`
	Assignees           []gitlabUser `json:"assignees"`
	Reviewers           []gitlabUser `json:"reviewers"`
	Milestone           *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	TimeStats struct {
		Estimate string `json:"human_time_estimate"`
		Spent    string `json:"human_total_time_spent"`
	} `json:"time_stats"`
	DiffRefs struct {
		BaseSHA  string `json:"base_sha"`
		StartSHA string `json:"start_sha"`
		HeadSHA  string `json:"head_sha"`
	} `json:"diff_refs"`
	// HeadPipeline is the last pipeline of the head commit.
	HeadPipeline *gitlabPipeline `json:"head_pipeline"`
}

type gitlabUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	State     string `json:"state"`
	AvatarURL string `json:"avatar_url"`
}

func (u gitlabUser) person() Person {
	person := Person{Username: u.Username, Name: u.Name, Avatar: safeWebURL(u.AvatarURL)}
	if u.ID > 0 {
		person.ID = strconv.FormatInt(u.ID, 10)
	}
	return person
}

// gitlabSidebar reads what the merge request itself lists, then asks for the
// approvals, the participants and the labels' colours; each of those may fail
// without losing the rest.
func (c *cliClient) gitlabSidebar(ctx context.Context, base string, mr gitlabMergeRequest) Sidebar {
	side := Sidebar{Milestone: "", TimeSpent: mr.TimeStats.Spent, TimeEstimate: mr.TimeStats.Estimate, ApprovalsLeft: -1}
	if mr.Milestone != nil {
		side.Milestone = mr.Milestone.Title
	}
	for _, user := range mr.Assignees {
		side.Assignees = append(side.Assignees, user.person())
	}
	approved := map[string]bool{}
	if data, err := c.api(ctx, "glab", base+"/approvals"); err == nil {
		var approvals struct {
			Left       *int `json:"approvals_left"`
			ApprovedBy []struct {
				User gitlabUser `json:"user"`
			} `json:"approved_by"`
		}
		if json.Unmarshal(data, &approvals) == nil {
			for _, entry := range approvals.ApprovedBy {
				approved[entry.User.Username] = true
			}
			if approvals.Left != nil {
				side.ApprovalsLeft = *approvals.Left
			}
		}
	}
	states := map[string]string{}
	if len(mr.Reviewers) > 0 {
		var reviewers []struct {
			User  gitlabUser `json:"user"`
			State string     `json:"state"`
		}
		if c.run(ctx, "glab", []string{"api", base + "/reviewers"}, &reviewers) == nil {
			for _, reviewer := range reviewers {
				states[reviewer.User.Username] = reviewer.State
			}
		}
	}
	for _, user := range mr.Reviewers {
		state := states[user.Username]
		side.Reviewers = append(side.Reviewers, Reviewer{Person: user.person(), Requested: true,
			Approved: approved[user.Username], ChangesRequested: state == "requested_changes",
			Awaited: !approved[user.Username] && (state == "unreviewed" || state == "review_started")})
	}
	if data, err := c.readPages(ctx, "glab", base+"/participants?per_page=100"); err == nil {
		var users []gitlabUser
		if json.Unmarshal(data, &users) == nil {
			for _, user := range users {
				side.Participants = append(side.Participants, user.person())
			}
		}
	}
	// One page only: these are just colours, and a large project has thousands.
	if data, err := c.api(ctx, "glab", "projects/:fullpath/labels?per_page=100"); err == nil {
		var labels []struct {
			Name      string `json:"name"`
			Color     string `json:"color"`
			TextColor string `json:"text_color"`
		}
		if json.Unmarshal(data, &labels) == nil {
			side.Labels = make(map[string]LabelStyle, len(labels))
			for _, label := range labels {
				side.Labels[label.Name] = LabelStyle{Color: label.Color, TextColor: label.TextColor}
			}
		}
	}
	return side
}

type gitlabDiff struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	Diff        string `json:"diff"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
	Collapsed   bool   `json:"collapsed"`
	TooLarge    bool   `json:"too_large"`
}

type gitlabCommit struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	AuthoredDate string `json:"authored_date"`
}

type gitlabDiscussion struct {
	ID    string       `json:"id"`
	Notes []gitlabNote `json:"notes"`
}

type gitlabNote struct {
	ID         int64  `json:"id"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
	Resolved   bool   `json:"resolved"`
	Resolvable bool   `json:"resolvable"`
	System     bool   `json:"system"`
	ResolvedBy *struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"resolved_by"`
	ResolvedAt string `json:"resolved_at"`
	Author     struct {
		Username  string `json:"username"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	} `json:"author"`
	Position *struct {
		NewPath string `json:"new_path"`
		OldPath string `json:"old_path"`
		NewLine int    `json:"new_line"`
		OldLine int    `json:"old_line"`
		Range   *struct {
			Start struct {
				NewLine int `json:"new_line"`
				OldLine int `json:"old_line"`
			} `json:"start"`
		} `json:"line_range"`
	} `json:"position"`
	Suggestions []gitlabSuggestion `json:"suggestions"`
}

// gitlabSuggestion is a change GitLab itself read in a comment, with whether
// it can still be applied.
type gitlabSuggestion struct {
	ID        int64  `json:"id"`
	FromLine  int    `json:"from_line"`
	ToLine    int    `json:"to_line"`
	CanApply  bool   `json:"appliable"`
	Applied   bool   `json:"applied"`
	ToContent string `json:"to_content"`
}

func (c *cliClient) getGitLab(ctx context.Context, number int) (Detail, error) {
	base := fmt.Sprintf("projects/:fullpath/merge_requests/%d", number)
	paths := []string{
		base,
		base + "/diffs?per_page=100",
		base + "/commits?per_page=100",
		base + "/discussions?per_page=100",
	}
	// Read at once: one after another, the reader waits for the sum of them.
	responses := make([][]byte, len(paths))
	failures := make([]error, len(paths))
	var reading safego.Group
	for i, endpoint := range paths {
		reading.Go(func() {
			if i == 0 {
				responses[i], failures[i] = c.api(ctx, "glab", endpoint)
			} else {
				responses[i], failures[i] = c.readPages(ctx, "glab", endpoint)
			}
		})
	}
	if err := reading.Wait(); err != nil {
		return Detail{}, err
	}
	for _, err := range failures {
		if err != nil {
			return Detail{}, fmt.Errorf("load GitLab merge request detail: %w", err)
		}
	}
	labelNames := map[int64]string{}
	if data, err := c.readPages(ctx, "glab", base+"/resource_label_events?per_page=100"); err == nil {
		var events []struct {
			Label *struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"label"`
		}
		if json.Unmarshal(data, &events) == nil {
			for _, event := range events {
				if event.Label != nil {
					labelNames[event.Label.ID] = event.Label.Name
				}
			}
		}
	}
	var mergeRequest gitlabMergeRequest
	mergeRequestErr := json.Unmarshal(responses[0], &mergeRequest)
	diffs, diffsErr := decodePart[gitlabDiff](responses[1])
	commits, commitsErr := decodePart[gitlabCommit](responses[2])
	discussions, discussionsErr := decodePart[gitlabDiscussion](responses[3])
	detail := Detail{
		State:       detailState(mergeRequest.State, false),
		Description: mergeRequest.Description, MergeStatus: normalizeWords(mergeRequest.DetailedMergeStatus),
		BaseSHA: mergeRequest.DiffRefs.BaseSHA, StartSHA: mergeRequest.DiffRefs.StartSHA, HeadSHA: mergeRequest.DiffRefs.HeadSHA,
		LabelNames: labelNames,
		Side:       c.gitlabSidebar(ctx, base, mergeRequest),
	}
	if err := detail.missFields(mergeRequestErr); err != nil {
		return Detail{}, fmt.Errorf("decode GitLab merge request detail: %w", err)
	}
	detail.miss(PartChanges, diffsErr)
	detail.miss(PartCommits, commitsErr)
	detail.miss(PartDiscussions, discussionsErr)
	var checksErr error
	detail.Checks, checksErr = c.gitlabChecks(ctx, mergeRequest.HeadPipeline)
	detail.miss(PartChecks, checksErr)
	for _, diff := range diffs {
		status := "Modified"
		switch {
		case diff.NewFile:
			status = "Added"
		case diff.DeletedFile:
			status = "Deleted"
		case diff.RenamedFile:
			status = "Renamed"
		}
		additions, deletions := patchStats(diff.Diff)
		detail.Files = append(detail.Files, ChangedFile{
			Path: diff.NewPath, PreviousPath: diff.OldPath, Status: status,
			Additions: additions, Deletions: deletions, Patch: diff.Diff,
			Truncated: diff.Collapsed || diff.TooLarge,
		})
	}
	for _, commit := range commits {
		detail.Commits = append(detail.Commits, ReviewCommit{
			SHA: commit.ID, Title: commit.Title, Author: commit.AuthorName, AuthoredAt: parseTime(commit.AuthoredDate),
		})
	}
	for _, discussion := range discussions {
		if len(discussion.Notes) == 0 {
			continue
		}
		root := gitlabComment(discussion.Notes[0])
		root.ID = discussion.ID
		for _, note := range discussion.Notes {
			if note.ResolvedBy != nil {
				root.ResolvedBy = note.ResolvedBy.Username
				if root.ResolvedBy == "" {
					root.ResolvedBy = note.ResolvedBy.Name
				}
				root.ResolvedAt = parseTime(note.ResolvedAt)
			}
		}
		for _, note := range discussion.Notes[1:] {
			// GitLab leaves a thread where it was once a push changes its line,
			// and says so in the thread as the one who pushed.
			if note.System && strings.HasPrefix(note.Body, "changed this line in ") {
				root.Outdated = true
				continue
			}
			comment := gitlabComment(note)
			root.Replies = append(root.Replies, Comment{ID: comment.ID, Author: comment.Author, AuthorAvatar: comment.AuthorAvatar,
				Body: comment.Body, CreatedAt: comment.CreatedAt, Suggestions: comment.Suggestions})
		}
		detail.Discussions = append(detail.Discussions, root)
	}
	return detail, nil
}

func gitlabComment(note gitlabNote) Discussion {
	author := note.Author.Username
	if author == "" {
		author = note.Author.Name
	}
	discussion := Discussion{
		ID: strconv.FormatInt(note.ID, 10), CommentID: strconv.FormatInt(note.ID, 10), Kind: DiscussionThread, Author: author, Body: note.Body,
		CreatedAt: parseTime(note.CreatedAt), AuthorAvatar: safeWebURL(note.Author.AvatarURL), Resolved: note.Resolved,
		Resolvable: note.Resolvable, System: note.System,
	}
	if note.Position != nil {
		discussion.Path = note.Position.NewPath
		discussion.Line = note.Position.NewLine
		if discussion.Path == "" {
			discussion.Path = note.Position.OldPath
		}
		if discussion.Line == 0 {
			discussion.Line = note.Position.OldLine
			discussion.OldSide = discussion.Line > 0
		}
		if lines := note.Position.Range; lines != nil {
			if lines.Start.NewLine == 0 && lines.Start.OldLine > 0 && note.Position.OldLine > 0 {
				// It begins at a removed line, which only the old side has.
				discussion.Line, discussion.OldSide = note.Position.OldLine, true
			}
			start := lines.Start.NewLine
			if discussion.OldSide {
				start = lines.Start.OldLine
			}
			if start > 0 && start < discussion.Line {
				discussion.StartLine = start
			}
		}
	}
	for i, suggested := range note.Suggestions {
		discussion.Suggestions = append(discussion.Suggestions, suggested.suggestion(discussion.Path, i))
	}
	return discussion
}

func firstLine(value string) string {
	if line, _, ok := strings.Cut(value, "\n"); ok {
		return line
	}
	return value
}

func patchStats(patch string) (additions, deletions int) {
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			additions++
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			deletions++
		}
	}
	return additions, deletions
}

type githubCheckRuns struct {
	CheckRuns partialList[struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HTMLURL    string `json:"html_url"`
		App        struct {
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"app"`
		Output struct {
			Title string `json:"title"`
		} `json:"output"`
	}] `json:"check_runs"`
}

func parseGitHubChecks(data []byte) ([]Check, error) {
	var raw githubCheckRuns
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode the checks: %w", err)
	}
	checks := make([]Check, 0, len(raw.CheckRuns.items))
	for _, run := range raw.CheckRuns.items {
		check := Check{
			Name: run.Name, App: run.App.Name, Status: run.Status, Conclusion: run.Conclusion,
			URL: safeWebURL(run.HTMLURL), Summary: run.Output.Title,
		}
		githubCheckActions(&check, run.App.Slug, run.HTMLURL)
		checks = append(checks, check)
	}
	holdRunningRuns(checks)
	return checks, raw.CheckRuns.missed()
}

// addRenderedImages reads the body_html of an answer, one object or a list.
func addRenderedImages(images *map[string]string, answer []byte) {
	type rendered struct {
		BodyHTML string `json:"body_html"`
	}
	var list []rendered
	if json.Unmarshal(answer, &list) != nil {
		var one rendered
		if json.Unmarshal(answer, &one) != nil {
			return
		}
		list = []rendered{one}
	}
	for _, item := range list {
		addSignedImages(images, item.BodyHTML)
	}
}
