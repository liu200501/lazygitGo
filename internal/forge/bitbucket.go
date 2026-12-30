package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Bitbucket pull requests come from the app's built-in Bitbucket client,
// which answers "api ENDPOINT" requests like gh api. {repository} expands to
// the repository's API path, {owner} to the Cloud workspace or the Data Center
// project key and {slug} to the repository's own name. Cloud endpoints are
// relative to https://api.bitbucket.org/2.0/; Data Center endpoints to the
// server root. Changes are in actions_bitbucket_cloud.go and
// actions_bitbucket_server.go: the two are different products.
const (
	bitbucketCloudTool  = "bitbucket"
	bitbucketServerTool = "bitbucket-server"
)

func isBitbucketTool(tool string) bool {
	return tool == bitbucketCloudTool || tool == bitbucketServerTool
}

// bitbucketCloudPageSize is the most Bitbucket Cloud returns per page.
const bitbucketCloudPageSize = 50

func bitbucketQuote(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}

// ---------------------------------------------------------------- listing

type bitbucketCloudUser struct {
	UUID        string `json:"uuid"`
	DisplayName string `json:"display_name"`
	Nickname    string `json:"nickname"`
	Links       struct {
		Avatar struct {
			Href string `json:"href"`
		} `json:"avatar"`
	} `json:"links"`
}

func (u bitbucketCloudUser) name() string {
	if u.Nickname != "" {
		return u.Nickname
	}
	return u.DisplayName
}

func (u bitbucketCloudUser) person() Person {
	return Person{ID: u.UUID, Username: u.name(), Name: u.DisplayName, Avatar: safeWebURL(u.Links.Avatar.Href)}
}

type bitbucketCloudEndpoint struct {
	Branch struct {
		Name string `json:"name"`
		// Of the target: the ways of merging into it.
		Strategies      []string `json:"merge_strategies"`
		DefaultStrategy string   `json:"default_merge_strategy"`
	} `json:"branch"`
	Commit struct {
		Hash string `json:"hash"`
	} `json:"commit"`
	Repository *struct {
		FullName string `json:"full_name"`
		Links    struct {
			HTML struct {
				Href string `json:"href"`
			} `json:"html"`
		} `json:"links"`
	} `json:"repository"`
}

type bitbucketCloudParticipant struct {
	User     bitbucketCloudUser `json:"user"`
	Role     string             `json:"role"`
	Approved bool               `json:"approved"`
	State    string             `json:"state"`
}

type bitbucketCloudPull struct {
	ID          int                    `json:"id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	State       string                 `json:"state"`
	Draft       bool                   `json:"draft"`
	Author      bitbucketCloudUser     `json:"author"`
	Source      bitbucketCloudEndpoint `json:"source"`
	Destination bitbucketCloudEndpoint `json:"destination"`
	CreatedOn   string                 `json:"created_on"`
	UpdatedOn   string                 `json:"updated_on"`
	Links       struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
	Reviewers    []bitbucketCloudUser        `json:"reviewers"`
	Participants []bitbucketCloudParticipant `json:"participants"`
	// CloseBranch asks for the source branch to be deleted with the merge.
	CloseBranch bool `json:"close_source_branch"`
}

// bitbucketState maps Cloud's OPEN/MERGED/DECLINED/SUPERSEDED and Data
// Center's OPEN/MERGED/DECLINED to the shared states.
func bitbucketState(value string) State {
	switch strings.ToUpper(value) {
	case "MERGED":
		return StateMerged
	case "DECLINED", "SUPERSEDED":
		return StateClosed
	}
	return StateOpen
}

// bitbucketReviewDecision summarizes reviewer verdicts the way the list
// shows GitHub's review decision.
func bitbucketReviewDecision(approved, changes bool) string {
	switch {
	case changes:
		return "Changes requested"
	case approved:
		return "Approved"
	}
	return ""
}

func (p bitbucketCloudPull) changeRequest() ChangeRequest {
	request := ChangeRequest{
		Provider: Bitbucket, Number: p.ID, Title: p.Title, State: bitbucketState(p.State), Draft: p.Draft,
		URL: safeWebURL(p.Links.HTML.Href), Author: p.Author.name(), AuthorAvatar: safeWebURL(p.Author.Links.Avatar.Href),
		SourceBranch: p.Source.Branch.Name, TargetBranch: p.Destination.Branch.Name, CreatedAt: parseTime(p.CreatedOn), UpdatedAt: parseTime(p.UpdatedOn),
	}
	if p.Source.Repository != nil && p.Destination.Repository != nil &&
		!strings.EqualFold(p.Source.Repository.FullName, p.Destination.Repository.FullName) {
		request.CrossRepo = true
		request.SourceRepoURL = safeWebURL(p.Source.Repository.Links.HTML.Href)
	}
	approved, changes := false, false
	for _, participant := range p.Participants {
		approved = approved || participant.Approved
		changes = changes || participant.State == "changes_requested"
	}
	request.ReviewDecision = bitbucketReviewDecision(approved, changes)
	return request
}

type bitbucketServerUser struct {
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
	AvatarURL    string `json:"avatarUrl"`
}

func (u bitbucketServerUser) username() string {
	if u.Name != "" {
		return u.Name
	}
	return u.DisplayName
}

func (u bitbucketServerUser) person(root string) Person {
	return Person{Username: u.username(), Name: u.DisplayName, Avatar: bitbucketServerAvatar(root, u.AvatarURL)}
}

type bitbucketServerParticipant struct {
	User     bitbucketServerUser `json:"user"`
	Role     string              `json:"role"`
	Approved bool                `json:"approved"`
	Status   string              `json:"status"`
}

type bitbucketServerRef struct {
	ID           string `json:"id"`
	DisplayID    string `json:"displayId"`
	LatestCommit string `json:"latestCommit"`
	Repository   struct {
		Slug    string `json:"slug"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
		Links struct {
			Self []struct {
				Href string `json:"href"`
			} `json:"self"`
		} `json:"links"`
	} `json:"repository"`
}

func (r bitbucketServerRef) repositoryKey() string {
	return strings.ToUpper(r.Repository.Project.Key) + "/" + strings.ToLower(r.Repository.Slug)
}

type bitbucketServerPull struct {
	ID           int                          `json:"id"`
	Version      int                          `json:"version"`
	Title        string                       `json:"title"`
	Description  string                       `json:"description"`
	State        string                       `json:"state"`
	Draft        bool                         `json:"draft"`
	CreatedDate  int64                        `json:"createdDate"`
	UpdatedDate  int64                        `json:"updatedDate"`
	ClosedDate   int64                        `json:"closedDate"`
	FromRef      bitbucketServerRef           `json:"fromRef"`
	ToRef        bitbucketServerRef           `json:"toRef"`
	Author       bitbucketServerParticipant   `json:"author"`
	Reviewers    []bitbucketServerParticipant `json:"reviewers"`
	Participants []bitbucketServerParticipant `json:"participants"`
	Links        struct {
		Self []struct {
			Href string `json:"href"`
		} `json:"self"`
	} `json:"links"`
}

func (p bitbucketServerPull) webURL() string {
	if len(p.Links.Self) > 0 {
		return safeWebURL(p.Links.Self[0].Href)
	}
	return ""
}

// bitbucketServerRoot is the server address (with any context path) a Data
// Center web link sits under, for resolving relative avatar paths.
func bitbucketServerRoot(link string) string {
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" {
		return ""
	}
	path := parsed.Path
	for _, marker := range []string{"/projects/", "/users/"} {
		if i := strings.Index(path, marker); i >= 0 {
			path = path[:i]
			break
		}
	}
	return parsed.Scheme + "://" + parsed.Host + strings.TrimRight(path, "/")
}

func bitbucketServerAvatar(root, avatar string) string {
	avatar = strings.TrimSpace(avatar)
	if avatar == "" {
		return ""
	}
	if strings.HasPrefix(avatar, "/") && !strings.HasPrefix(avatar, "//") && root != "" {
		avatar = root + avatar
	}
	return safeWebURL(avatar)
}

func millisTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func (p bitbucketServerPull) changeRequest() ChangeRequest {
	link := p.webURL()
	root := bitbucketServerRoot(link)
	request := ChangeRequest{
		Provider: Bitbucket, Number: p.ID, Title: p.Title, State: bitbucketState(p.State), Draft: p.Draft,
		URL: link, Author: p.Author.User.username(), AuthorAvatar: bitbucketServerAvatar(root, p.Author.User.AvatarURL),
		SourceBranch: p.FromRef.DisplayID, TargetBranch: p.ToRef.DisplayID, CreatedAt: millisTime(p.CreatedDate), UpdatedAt: millisTime(p.UpdatedDate),
		EndedAt: millisTime(p.ClosedDate),
	}
	if p.FromRef.Repository.Slug != "" && p.FromRef.repositoryKey() != p.ToRef.repositoryKey() {
		request.CrossRepo = true
		if links := p.FromRef.Repository.Links.Self; len(links) > 0 {
			request.SourceRepoURL = safeWebURL(strings.TrimSuffix(links[0].Href, "/browse"))
		}
	}
	approved, changes := false, false
	for _, reviewer := range p.Reviewers {
		approved = approved || reviewer.Approved || reviewer.Status == "APPROVED"
		changes = changes || reviewer.Status == "NEEDS_WORK"
	}
	request.ReviewDecision = bitbucketReviewDecision(approved, changes)
	return request
}

// searchBitbucket lists one page of pull requests. Filters Bitbucket cannot
// apply on the server (labels, assignees) do not exist there and are ignored;
// Data Center's missing date filter is applied to the page it returns.
func (c *cliClient) searchBitbucket(ctx context.Context, tool string, query Query, filter StateFilter, limit int) ([]ChangeRequest, error) {
	page := max(query.Page, 1)
	if tool == bitbucketCloudTool {
		return c.searchBitbucketCloud(ctx, query, filter, limit, page)
	}
	return c.searchBitbucketServer(ctx, query, filter, limit, page)
}

func bitbucketCloudQuery(query Query) string {
	var clauses []string
	if text := strings.TrimSpace(query.Text); text != "" {
		clauses = append(clauses, fmt.Sprintf("(title ~ %s OR description ~ %s)", bitbucketQuote(text), bitbucketQuote(text)))
	}
	if query.Author != "" {
		clauses = append(clauses, "author.nickname = "+bitbucketQuote(query.Author))
	}
	if query.Reviewer != "" {
		clauses = append(clauses, "reviewers.nickname = "+bitbucketQuote(query.Reviewer))
	}
	if query.SourceBranch != "" {
		clauses = append(clauses, "source.branch.name = "+bitbucketQuote(query.SourceBranch))
	}
	if query.TargetBranch != "" {
		clauses = append(clauses, "destination.branch.name = "+bitbucketQuote(query.TargetBranch))
	}
	from, to := query.updatedRange()
	if !from.IsZero() {
		clauses = append(clauses, "updated_on >= "+from.Format("2006-01-02T15:04:05+00:00"))
	}
	if !to.IsZero() {
		clauses = append(clauses, "updated_on <= "+to.Format("2006-01-02T15:04:05+00:00"))
	}
	switch query.Draft {
	case DraftOnly:
		clauses = append(clauses, "draft = true")
	case DraftExclude:
		clauses = append(clauses, "draft = false")
	}
	return strings.Join(clauses, " AND ")
}

func bitbucketCloudSort(query Query) string {
	field, direction := query.sortValues()
	name := "updated_on"
	if field == SortCreated {
		name = "created_on"
	}
	if direction == SortDescending {
		return "-" + name
	}
	return name
}

func (c *cliClient) searchBitbucketCloud(ctx context.Context, query Query, filter StateFilter, limit, page int) ([]ChangeRequest, error) {
	values := url.Values{}
	switch filter {
	case FilterOpen:
		values.Add("state", "OPEN")
	case FilterMerged:
		values.Add("state", "MERGED")
	case FilterClosed:
		values.Add("state", "DECLINED")
		values.Add("state", "SUPERSEDED")
	default:
		for _, state := range []string{"OPEN", "MERGED", "DECLINED", "SUPERSEDED"} {
			values.Add("state", state)
		}
	}
	if q := bitbucketCloudQuery(query); q != "" {
		values.Set("q", q)
	}
	values.Set("sort", bitbucketCloudSort(query))
	// Reviewer verdicts are not in the listing unless asked for.
	values.Set("fields", "+values.participants")
	// A page of limit items is one Cloud page when it fits, otherwise
	// consecutive full Cloud pages.
	pageSize, pagesPerPage := limit, 1
	if limit > bitbucketCloudPageSize {
		pageSize = bitbucketCloudPageSize
		pagesPerPage = (limit + bitbucketCloudPageSize - 1) / bitbucketCloudPageSize
	}
	values.Set("pagelen", strconv.Itoa(pageSize))
	var items []ChangeRequest
	for n := 0; n < pagesPerPage; n++ {
		values.Set("page", strconv.Itoa((page-1)*pagesPerPage+n+1))
		output, err := c.runner.RunHostingCommand(ctx, bitbucketCloudTool, []string{"api", "{repository}/pullrequests?" + values.Encode()})
		if err != nil {
			return nil, err
		}
		var response struct {
			Values json.RawMessage `json:"values"`
			Next   string          `json:"next"`
		}
		if err := json.Unmarshal([]byte(output), &response); err != nil {
			return nil, fmt.Errorf("decode Bitbucket pull requests: %w", err)
		}
		pulls, err := bitbucketPulls[bitbucketCloudPull](ctx, response.Values)
		if err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			items = append(items, pull.changeRequest())
		}
		if response.Next == "" {
			break
		}
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (c *cliClient) searchBitbucketServer(ctx context.Context, query Query, filter StateFilter, limit, page int) ([]ChangeRequest, error) {
	values := url.Values{}
	switch filter {
	case FilterOpen:
		values.Set("state", "OPEN")
	case FilterMerged:
		values.Set("state", "MERGED")
	case FilterClosed:
		values.Set("state", "DECLINED")
	default:
		values.Set("state", "ALL")
	}
	if text := strings.TrimSpace(query.Text); text != "" {
		values.Set("filterText", text)
	}
	// Data Center filters by one branch: the source when given, else the target.
	if query.SourceBranch != "" {
		values.Set("at", "refs/heads/"+query.SourceBranch)
		values.Set("direction", "OUTGOING")
	} else if query.TargetBranch != "" {
		values.Set("at", "refs/heads/"+query.TargetBranch)
		values.Set("direction", "INCOMING")
	}
	role := 0
	for _, filter := range [][2]string{{"AUTHOR", query.Author}, {"REVIEWER", query.Reviewer}} {
		if filter[1] == "" {
			continue
		}
		role++
		values.Set("role."+strconv.Itoa(role), filter[0])
		values.Set("username."+strconv.Itoa(role), filter[1])
	}
	switch query.Draft {
	case DraftOnly:
		values.Set("draft", "true")
	case DraftExclude:
		values.Set("draft", "false")
	}
	if _, direction := query.sortValues(); direction == SortAscending {
		values.Set("order", "OLDEST")
	} else {
		values.Set("order", "NEWEST")
	}
	values.Set("avatarSize", "64")
	values.Set("limit", strconv.Itoa(limit))
	from, to := query.updatedRange()
	keep := func(request ChangeRequest) bool {
		return (from.IsZero() || !request.UpdatedAt.Before(from)) && (to.IsZero() || !request.UpdatedAt.After(to)) &&
			(query.TargetBranch == "" || request.TargetBranch == query.TargetBranch)
	}
	// Dates, and a target beside a source, are checked here, so then a page is
	// filled from as many of the server's as it takes, read from the start.
	start, skip, pages := (page-1)*limit, 0, 1
	if !from.IsZero() || !to.IsZero() || query.SourceBranch != "" && query.TargetBranch != "" {
		start, skip, pages = 0, (page-1)*limit, bitbucketFilterPages
	}
	var items []ChangeRequest
	for ; pages > 0 && len(items) < skip+limit; pages-- {
		values.Set("start", strconv.Itoa(start))
		output, err := c.runner.RunHostingCommand(ctx, bitbucketServerTool, []string{"api", "{repository}/pull-requests?" + values.Encode()})
		if err != nil {
			return nil, err
		}
		var response struct {
			Values     json.RawMessage `json:"values"`
			IsLastPage bool            `json:"isLastPage"`
			Next       int             `json:"nextPageStart"`
		}
		if err := json.Unmarshal([]byte(output), &response); err != nil {
			return nil, fmt.Errorf("decode Bitbucket pull requests: %w", err)
		}
		pulls, err := bitbucketPulls[bitbucketServerPull](ctx, response.Values)
		if err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			if request := pull.changeRequest(); keep(request) {
				items = append(items, request)
			}
		}
		if response.IsLastPage || response.Next <= start {
			break
		}
		start = response.Next
	}
	return items[min(skip, len(items)):min(skip+limit, len(items))], nil
}

// bitbucketPulls reads the pull requests of a page, which may have none at all.
func bitbucketPulls[T any](ctx context.Context, values json.RawMessage) ([]T, error) {
	if len(values) == 0 {
		return nil, nil
	}
	pulls, _, err := decodeList[T](ctx, values)
	if err != nil {
		return nil, fmt.Errorf("decode Bitbucket pull requests: %w", err)
	}
	return pulls, nil
}

// bitbucketFilterPages bounds how many pages one filtered listing reads.
const bitbucketFilterPages = 20

// ---------------------------------------------------------------- detail

// splitUnifiedDiff cuts a whole-request diff into per-file hunks, keyed by
// the new path (the old path for a deletion). Patches start at the first
// "@@" like GitHub's, so the review view parses them the same way.
func splitUnifiedDiff(diff string) map[string]string {
	patches := map[string]string{}
	var path string
	var oldPath string
	var body []string
	inHunks := false
	flush := func() {
		key := path
		if key == "" || key == "/dev/null" {
			key = oldPath
		}
		if key != "" && len(body) > 0 {
			patches[key] = strings.TrimRight(strings.Join(body, "\n"), "\n")
		}
		path, oldPath, body, inHunks = "", "", nil, false
	}
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			// diff --git a/x b/y: a fallback when ---/+++ lines are absent.
			if _, after, ok := strings.Cut(line, " b/"); ok {
				path = after
			}
		case !inHunks && strings.HasPrefix(line, "--- "):
			oldPath = diffHeaderPath(line, "--- ", "a/", "src://")
		case !inHunks && strings.HasPrefix(line, "+++ "):
			path = diffHeaderPath(line, "+++ ", "b/", "dst://")
		case strings.HasPrefix(line, "@@"):
			inHunks = true
			body = append(body, line)
		case inHunks:
			body = append(body, line)
		}
	}
	flush()
	return patches
}

// diffHeaderPath is the file a "--- a/x" or "+++ b/x" line names. Git ends a
// name with spaces in it with a tab, and quotes one with unusual characters.
// Bitbucket Data Center writes src:// and dst:// for a/ and b/.
func diffHeaderPath(line, marker string, sides ...string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(line, marker), "\t")
	if strings.HasPrefix(name, `"`) {
		if unquoted, err := strconv.Unquote(name); err == nil {
			name = unquoted
		}
	}
	for _, side := range sides {
		if path, ok := strings.CutPrefix(name, side); ok {
			return path
		}
	}
	return name
}

// bitbucketThread is one comment with the comments that answer it.
type bitbucketThread struct {
	discussion Discussion
	parent     string
}

// flattenBitbucketThreads turns comments that name their parent into
// discussions with their whole reply tree in order.
func flattenBitbucketThreads(comments []bitbucketThread) []Discussion {
	children := map[string][]int{}
	byID := map[string]int{}
	for i, comment := range comments {
		byID[comment.discussion.ID] = i
	}
	var roots []int
	for i, comment := range comments {
		if _, ok := byID[comment.parent]; comment.parent != "" && ok {
			children[comment.parent] = append(children[comment.parent], i)
		} else {
			roots = append(roots, i)
		}
	}
	result := make([]Discussion, 0, len(roots))
	for _, index := range roots {
		root := comments[index].discussion
		var walk func(id string)
		walk = func(id string) {
			for _, child := range children[id] {
				reply := comments[child].discussion
				// One that was deleted stays only for the answers under it.
				if reply.CommentID != "" || len(children[reply.ID]) > 0 {
					root.Replies = append(root.Replies, Comment{
						ID: reply.CommentID, Author: reply.Author, AuthorAvatar: reply.AuthorAvatar, Body: reply.Body, CreatedAt: reply.CreatedAt,
					})
				}
				walk(reply.ID)
			}
		}
		walk(root.ID)
		result = append(result, root)
	}
	return result
}

func (c *cliClient) bitbucketAPI(ctx context.Context, tool, endpoint string) ([]byte, error) {
	output, err := c.runner.RunHostingCommand(ctx, tool, []string{"api", endpoint})
	if err != nil {
		return nil, err
	}
	return []byte(output), nil
}

func (c *cliClient) getBitbucketCloud(ctx context.Context, number int) (Detail, error) {
	base := fmt.Sprintf("{repository}/pullrequests/%d", number)
	var pull bitbucketCloudPull
	data, err := c.bitbucketAPI(ctx, bitbucketCloudTool, base)
	if err != nil {
		return Detail{}, fmt.Errorf("load Bitbucket pull request: %w", err)
	}
	pullErr := json.Unmarshal(data, &pull)
	detail := Detail{
		State: bitbucketState(pull.State), Description: pull.Description,
		BaseSHA: pull.Destination.Commit.Hash, StartSHA: pull.Destination.Commit.Hash, HeadSHA: pull.Source.Commit.Hash,
		Side: Sidebar{ApprovalsLeft: -1},
	}
	if err := detail.missFields(pullErr); err != nil {
		return Detail{}, fmt.Errorf("decode Bitbucket pull request: %w", err)
	}
	// Reviewers first, as asked; anyone else who approved is still a reviewer.
	seen := map[string]int{}
	for _, reviewer := range pull.Reviewers {
		seen[reviewer.name()] = len(detail.Side.Reviewers)
		detail.Side.Reviewers = append(detail.Side.Reviewers, Reviewer{Person: reviewer.person(), Requested: true, Awaited: true})
	}
	for _, participant := range pull.Participants {
		name, changes := participant.User.name(), participant.State == "changes_requested"
		if index, ok := seen[name]; ok {
			reviewer := &detail.Side.Reviewers[index]
			reviewer.Approved, reviewer.ChangesRequested = participant.Approved, changes
			reviewer.Awaited = !participant.Approved && !changes
		} else if participant.Approved || changes || participant.Role == "REVIEWER" {
			seen[name] = len(detail.Side.Reviewers)
			detail.Side.Reviewers = append(detail.Side.Reviewers, Reviewer{Person: participant.User.person(), Approved: participant.Approved, ChangesRequested: changes})
		}
		detail.Side.Participants = append(detail.Side.Participants, participant.User.person())
	}
	switch decision := pull.changeRequest().ReviewDecision; decision {
	case "":
		if bitbucketState(pull.State) == StateOpen {
			detail.MergeStatus = "Not approved"
		}
	default:
		detail.MergeStatus = decision
	}

	var diffstat struct {
		Values partialList[struct {
			Status       string `json:"status"`
			LinesAdded   int    `json:"lines_added"`
			LinesRemoved int    `json:"lines_removed"`
			Old          *struct {
				Path string `json:"path"`
			} `json:"old"`
			New *struct {
				Path string `json:"path"`
			} `json:"new"`
		}] `json:"values"`
	}
	if data, err := c.bitbucketAPI(ctx, bitbucketCloudTool, base+"/diffstat?pagelen=500"); err != nil {
		return Detail{}, fmt.Errorf("load Bitbucket changed files: %w", err)
	} else {
		err := json.Unmarshal(data, &diffstat)
		detail.miss(PartChanges, cmp.Or(err, diffstat.Values.missed()))
	}
	patches := map[string]string{}
	diff, diffErr := c.bitbucketAPI(ctx, bitbucketCloudTool, base+"/diff")
	if diffErr == nil {
		patches = splitUnifiedDiff(string(diff))
	}
	detail.miss(PartChanges, diffErr)
	for _, entry := range diffstat.Values.items {
		file := ChangedFile{Status: normalizeWords(entry.Status), Additions: entry.LinesAdded, Deletions: entry.LinesRemoved}
		if entry.New != nil {
			file.Path = entry.New.Path
		}
		if entry.Old != nil {
			file.PreviousPath = entry.Old.Path
			if file.Path == "" {
				file.Path = entry.Old.Path
			}
		}
		if file.Status == "Removed" {
			file.Status = "Deleted"
		}
		file.Patch = patches[file.Path]
		file.Truncated = file.Patch == ""
		detail.Files = append(detail.Files, file)
	}

	var commits struct {
		Values partialList[struct {
			Hash    string `json:"hash"`
			Message string `json:"message"`
			Date    string `json:"date"`
			Author  struct {
				Raw  string              `json:"raw"`
				User *bitbucketCloudUser `json:"user"`
			} `json:"author"`
		}] `json:"values"`
	}
	if data, err := c.bitbucketAPI(ctx, bitbucketCloudTool, base+"/commits?pagelen=100"); err == nil {
		err = json.Unmarshal(data, &commits)
		detail.miss(PartCommits, cmp.Or(err, commits.Values.missed()))
		for _, commit := range commits.Values.items {
			author := strings.TrimSpace(commit.Author.Raw)
			if name, _, ok := strings.Cut(author, " <"); ok {
				author = name
			}
			if commit.Author.User != nil && commit.Author.User.name() != "" {
				author = commit.Author.User.name()
			}
			detail.Commits = append(detail.Commits, ReviewCommit{
				SHA: commit.Hash, Title: firstLine(commit.Message), Author: author, AuthoredAt: parseTime(commit.Date),
			})
		}
	}

	var comments []bitbucketThread
	for next := base + "/comments?pagelen=100"; next != ""; {
		data, err := c.bitbucketAPI(ctx, bitbucketCloudTool, next)
		if err != nil {
			return Detail{}, fmt.Errorf("load Bitbucket comments: %w", err)
		}
		var page struct {
			Next   string `json:"next"`
			Values partialList[struct {
				ID        int64              `json:"id"`
				CreatedOn string             `json:"created_on"`
				Deleted   bool               `json:"deleted"`
				Pending   bool               `json:"pending"`
				User      bitbucketCloudUser `json:"user"`
				Content   struct {
					Raw string `json:"raw"`
				} `json:"content"`
				Parent *struct {
					ID int64 `json:"id"`
				} `json:"parent"`
				Inline *struct {
					Path      string `json:"path"`
					From      *int   `json:"from"`
					To        *int   `json:"to"`
					StartFrom *int   `json:"start_from"`
					StartTo   *int   `json:"start_to"`
					Outdated  bool   `json:"outdated"`
				} `json:"inline"`
				Resolution *struct {
					User      bitbucketCloudUser `json:"user"`
					CreatedOn string             `json:"created_on"`
				} `json:"resolution"`
			}] `json:"values"`
		}
		err = json.Unmarshal(data, &page)
		detail.miss(PartDiscussions, cmp.Or(err, page.Values.missed()))
		for _, comment := range page.Values.items {
			if comment.Pending {
				continue
			}
			discussion := Discussion{
				ID: strconv.FormatInt(comment.ID, 10), Kind: DiscussionThread, Author: comment.User.name(),
				AuthorAvatar: safeWebURL(comment.User.Links.Avatar.Href), Body: comment.Content.Raw,
				CreatedAt: parseTime(comment.CreatedOn),
			}
			discussion.ReplyID, discussion.CommentID = discussion.ID, discussion.ID
			if comment.Deleted {
				discussion.Body, discussion.CommentID = "(deleted)", ""
			}
			if inline := comment.Inline; inline != nil {
				discussion.Path = inline.Path
				discussion.Outdated = inline.Outdated
				start := inline.StartTo
				if inline.To != nil {
					discussion.Line = *inline.To
				} else if inline.From != nil {
					discussion.Line, discussion.OldSide = *inline.From, true
					start = inline.StartFrom
				}
				if start != nil && *start < discussion.Line {
					discussion.StartLine = *start
				}
			}
			if comment.Resolution != nil {
				discussion.Resolved = true
				discussion.ResolvedBy = comment.Resolution.User.name()
				discussion.ResolvedAt = parseTime(comment.Resolution.CreatedOn)
			}
			parent := ""
			if comment.Parent != nil {
				parent = strconv.FormatInt(comment.Parent.ID, 10)
			}
			comments = append(comments, bitbucketThread{discussion: discussion, parent: parent})
		}
		next = bitbucketCloudNext(page.Next)
	}
	for _, discussion := range flattenBitbucketThreads(comments) {
		if discussion.Body == "(deleted)" && len(discussion.Replies) == 0 {
			continue
		}
		// Cloud resolves top-level comment threads, inline or not.
		discussion.Resolvable = true
		detail.Discussions = append(detail.Discussions, discussion)
	}

	var statuses struct {
		Values partialList[struct {
			State       string `json:"state"`
			Key         string `json:"key"`
			Name        string `json:"name"`
			URL         string `json:"url"`
			Description string `json:"description"`
		}] `json:"values"`
	}
	data, err = c.bitbucketAPI(ctx, bitbucketCloudTool, base+"/statuses?pagelen=100")
	if err == nil {
		err = json.Unmarshal(data, &statuses)
	}
	detail.miss(PartChecks, cmp.Or(err, statuses.Values.missed()))
	if err == nil {
		for _, status := range statuses.Values.items {
			detail.Checks = append(detail.Checks, bitbucketCheck(status.State, status.Key, status.Name, status.URL, status.Description))
		}
		detail.Checks = c.bitbucketPipelineChecks(ctx, detail.Checks)
	}
	return detail, nil
}

// bitbucketCloudNext makes Cloud's absolute "next" page link relative to the
// API root, or empty when it points anywhere else.
func bitbucketCloudNext(next string) string {
	const root = "https://api.bitbucket.org/2.0/"
	if !strings.HasPrefix(next, root) {
		return ""
	}
	return strings.TrimPrefix(next, root)
}

// bitbucketCheck maps a build status (SUCCESSFUL, FAILED, INPROGRESS,
// STOPPED, CANCELLED, UNKNOWN) to the shared check shape.
func bitbucketCheck(state, key, name, link, description string) Check {
	if name == "" {
		name = key
	}
	check := Check{Name: name, App: "Bitbucket", URL: safeWebURL(link), Summary: description}
	switch strings.ToUpper(state) {
	case "INPROGRESS", "PENDING":
		check.Status = "in_progress"
	case "SUCCESSFUL":
		check.Status, check.Conclusion = "completed", "success"
	case "FAILED":
		check.Status, check.Conclusion = "completed", "failure"
	case "STOPPED", "CANCELLED":
		check.Status, check.Conclusion = "completed", "cancelled"
	default:
		check.Status, check.Conclusion = "completed", "neutral"
	}
	return check
}

type bitbucketServerComment struct {
	// Properties says APPLIED of a comment whose suggestion was committed.
	Properties struct {
		Suggestion string `json:"suggestionState"`
	} `json:"properties"`
	ID             int64                    `json:"id"`
	Version        int                      `json:"version"`
	Text           string                   `json:"text"`
	Author         bitbucketServerUser      `json:"author"`
	CreatedDate    int64                    `json:"createdDate"`
	State          string                   `json:"state"`
	Severity       string                   `json:"severity"`
	ThreadResolved bool                     `json:"threadResolved"`
	ThreadResolver *bitbucketServerUser     `json:"threadResolver"`
	ResolvedDate   int64                    `json:"threadResolvedDate"`
	Comments       []bitbucketServerComment `json:"comments"`
}

type bitbucketServerAnchor struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	LineType string `json:"lineType"`
	FileType string `json:"fileType"`
	Orphaned bool   `json:"orphaned"`
	// Marker is the first line of a comment on several, on the side its type
	// says; Span is all of them, on both.
	Marker *struct {
		Line int    `json:"startLine"`
		Type string `json:"startLineType"`
	} `json:"multilineMarker"`
	Span *struct {
		NewFirst int `json:"dstSpanStart"`
		OldFirst int `json:"srcSpanStart"`
	} `json:"multilineSpan"`
}

func (a bitbucketServerAnchor) oldSide() bool { return a.FileType == "FROM" || a.LineType == "REMOVED" }

// first is the first line of a comment on several, on the side the last one is
// on; 0 for a comment on one.
func (a bitbucketServerAnchor) first() int {
	first := 0
	if a.Marker != nil && (a.Marker.Type == "REMOVED") == a.oldSide() {
		first = a.Marker.Line
	}
	if a.Span != nil {
		first = a.Span.NewFirst
		if a.oldSide() {
			first = a.Span.OldFirst
		}
	}
	if first >= a.Line {
		return 0
	}
	return first
}

func (c *cliClient) getBitbucketServer(ctx context.Context, number int) (Detail, error) {
	base := fmt.Sprintf("{repository}/pull-requests/%d", number)
	var pull bitbucketServerPull
	data, err := c.bitbucketAPI(ctx, bitbucketServerTool, base+"?avatarSize=64")
	if err != nil {
		return Detail{}, fmt.Errorf("load Bitbucket pull request: %w", err)
	}
	pullErr := json.Unmarshal(data, &pull)
	root := bitbucketServerRoot(pull.webURL())
	detail := Detail{
		State: bitbucketState(pull.State), Description: pull.Description,
		BaseSHA: pull.ToRef.LatestCommit, StartSHA: pull.ToRef.LatestCommit, HeadSHA: pull.FromRef.LatestCommit,
		Side: Sidebar{ApprovalsLeft: -1},
	}
	if err := detail.missFields(pullErr); err != nil {
		return Detail{}, fmt.Errorf("decode Bitbucket pull request: %w", err)
	}
	for _, reviewer := range pull.Reviewers {
		approved, changes := reviewer.Approved || reviewer.Status == "APPROVED", reviewer.Status == "NEEDS_WORK"
		detail.Side.Reviewers = append(detail.Side.Reviewers, Reviewer{Person: reviewer.User.person(root), Requested: true,
			Approved: approved, ChangesRequested: changes, Awaited: !approved && !changes})
	}
	for _, participant := range pull.Participants {
		detail.Side.Participants = append(detail.Side.Participants, participant.User.person(root))
	}
	if decision := pull.changeRequest().ReviewDecision; decision != "" {
		detail.MergeStatus = decision
	} else if bitbucketState(pull.State) == StateOpen {
		detail.MergeStatus = "Not approved"
	}
	if data, err := c.bitbucketAPI(ctx, bitbucketServerTool, base+"/merge"); err == nil {
		var merge bitbucketServerMerge
		if json.Unmarshal(data, &merge) == nil && bitbucketState(pull.State) == StateOpen {
			switch {
			case merge.conflicts():
				detail.MergeStatus = "Conflict"
			case merge.CanMerge:
				detail.MergeStatus = "Mergeable"
			}
		}
	}

	var changes struct {
		Values partialList[struct {
			Type string `json:"type"`
			Path struct {
				ToString string `json:"toString"`
			} `json:"path"`
			SrcPath *struct {
				ToString string `json:"toString"`
			} `json:"srcPath"`
		}] `json:"values"`
	}
	if data, err := c.bitbucketAPI(ctx, bitbucketServerTool, base+"/changes?limit=1000"); err != nil {
		return Detail{}, fmt.Errorf("load Bitbucket changed files: %w", err)
	} else {
		err := json.Unmarshal(data, &changes)
		detail.miss(PartChanges, cmp.Or(err, changes.Values.missed()))
	}
	patches := map[string]string{}
	diff, diffErr := c.bitbucketAPI(ctx, bitbucketServerTool, base+".diff?contextLines=3")
	if diffErr == nil {
		patches = splitUnifiedDiff(string(diff))
	}
	detail.miss(PartChanges, diffErr)
	for _, change := range changes.Values.items {
		file := ChangedFile{Path: change.Path.ToString}
		if change.SrcPath != nil && change.SrcPath.ToString != file.Path {
			file.PreviousPath = change.SrcPath.ToString
		}
		switch change.Type {
		case "ADD":
			file.Status = "Added"
		case "DELETE":
			file.Status = "Deleted"
		case "MOVE":
			file.Status = "Renamed"
		case "COPY":
			file.Status = "Copied"
		default:
			file.Status = "Modified"
		}
		file.Patch = patches[file.Path]
		file.Truncated = file.Patch == "" && file.Status != "Renamed"
		file.Additions, file.Deletions = patchStats(file.Patch)
		detail.Files = append(detail.Files, file)
	}

	var commits struct {
		Values partialList[struct {
			ID              string              `json:"id"`
			Message         string              `json:"message"`
			Author          bitbucketServerUser `json:"author"`
			AuthorTimestamp int64               `json:"authorTimestamp"`
		}] `json:"values"`
	}
	if data, err := c.bitbucketAPI(ctx, bitbucketServerTool, base+"/commits?limit=100"); err == nil {
		err = json.Unmarshal(data, &commits)
		detail.miss(PartCommits, cmp.Or(err, commits.Values.missed()))
		for _, commit := range commits.Values.items {
			detail.Commits = append(detail.Commits, ReviewCommit{
				SHA: commit.ID, Title: firstLine(commit.Message), Author: commit.Author.username(), AuthoredAt: millisTime(commit.AuthorTimestamp),
			})
		}
	}

	discussions, err := c.bitbucketServerDiscussions(ctx, base, root, &detail)
	if err != nil {
		return Detail{}, err
	}
	detail.Discussions = discussions

	if detail.HeadSHA != "" {
		var statuses struct {
			Values partialList[struct {
				State       string `json:"state"`
				Key         string `json:"key"`
				Name        string `json:"name"`
				URL         string `json:"url"`
				Description string `json:"description"`
			}] `json:"values"`
		}
		endpoint := "rest/build-status/1.0/commits/" + url.PathEscape(detail.HeadSHA) + "?limit=100"
		if data, err := c.bitbucketAPI(ctx, bitbucketServerTool, endpoint); err == nil {
			err = json.Unmarshal(data, &statuses)
			detail.miss(PartChecks, cmp.Or(err, statuses.Values.missed()))
			for _, status := range statuses.Values.items {
				detail.Checks = append(detail.Checks, bitbucketCheck(status.State, status.Key, status.Name, status.URL, status.Description))
			}
		}
	}
	return detail, nil
}

// bitbucketServerDiscussions reads comment threads from the activity stream.
// A thread may appear more than once (once per comment added to it) with its
// replies nested; the newest copy of each thread wins. detail is told of what
// could not be read.
func (c *cliClient) bitbucketServerDiscussions(ctx context.Context, base, root string, detail *Detail) ([]Discussion, error) {
	type thread struct {
		comment bitbucketServerComment
		anchor  *bitbucketServerAnchor
	}
	threads := map[int64]thread{}
	var order []int64
	nested := map[int64]bool{}
	var system []Discussion
	var markNested func(comments []bitbucketServerComment)
	markNested = func(comments []bitbucketServerComment) {
		for _, comment := range comments {
			nested[comment.ID] = true
			markNested(comment.Comments)
		}
	}
	for start, pages := 0, 0; pages < 20; pages++ {
		data, err := c.bitbucketAPI(ctx, bitbucketServerTool, fmt.Sprintf("%s/activities?limit=100&start=%d&avatarSize=64", base, start))
		if err != nil {
			return nil, fmt.Errorf("load Bitbucket comments: %w", err)
		}
		var page struct {
			IsLastPage    bool `json:"isLastPage"`
			NextPageStart int  `json:"nextPageStart"`
			Values        partialList[struct {
				Action        string                  `json:"action"`
				CreatedDate   int64                   `json:"createdDate"`
				User          bitbucketServerUser     `json:"user"`
				Comment       *bitbucketServerComment `json:"comment"`
				CommentAnchor *bitbucketServerAnchor  `json:"commentAnchor"`
			}] `json:"values"`
		}
		err = json.Unmarshal(data, &page)
		detail.miss(PartDiscussions, cmp.Or(err, page.Values.missed()))
		for _, activity := range page.Values.items {
			switch activity.Action {
			case "COMMENTED":
				if activity.Comment == nil {
					continue
				}
				markNested(activity.Comment.Comments)
				if _, ok := threads[activity.Comment.ID]; !ok {
					order = append(order, activity.Comment.ID)
					// Activities are newest first: the first copy is current.
					threads[activity.Comment.ID] = thread{comment: *activity.Comment, anchor: activity.CommentAnchor}
				}
			case "APPROVED", "UNAPPROVED", "REVIEWED", "MERGED", "DECLINED", "REOPENED", "OPENED":
				words := map[string]string{
					"APPROVED": "approved", "UNAPPROVED": "removed their approval", "REVIEWED": "marked as needs work",
					"MERGED": "merged", "DECLINED": "declined", "REOPENED": "reopened", "OPENED": "opened",
				}
				system = append(system, Discussion{
					ID: fmt.Sprintf("activity-%s-%d", strings.ToLower(activity.Action), activity.CreatedDate), Kind: DiscussionThread,
					Author: activity.User.username(), AuthorAvatar: bitbucketServerAvatar(root, activity.User.AvatarURL),
					Body: words[activity.Action], CreatedAt: millisTime(activity.CreatedDate), System: true,
				})
			}
		}
		if err != nil || page.IsLastPage || page.Values.total == 0 {
			break
		}
		start = page.NextPageStart
	}
	var result []Discussion
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		if nested[id] {
			continue // a reply, shown inside its thread
		}
		item := threads[id]
		discussion := bitbucketServerDiscussion(item.comment, root)
		discussion.Resolvable = true
		if item.anchor != nil {
			discussion.Path, discussion.Line, discussion.StartLine = item.anchor.Path, item.anchor.Line, item.anchor.first()
			discussion.OldSide = item.anchor.oldSide()
			discussion.Outdated = item.anchor.Orphaned
			discussion.Suggestions = item.comment.suggestions(discussion)
		}
		var walk func(comments []bitbucketServerComment)
		walk = func(comments []bitbucketServerComment) {
			for _, reply := range comments {
				discussion.Replies = append(discussion.Replies, Comment{
					ID: strconv.FormatInt(reply.ID, 10), Author: reply.Author.username(),
					AuthorAvatar: bitbucketServerAvatar(root, reply.Author.AvatarURL), Body: reply.Text, CreatedAt: millisTime(reply.CreatedDate),
					Suggestions: reply.suggestions(discussion),
				})
				walk(reply.Comments)
			}
		}
		walk(item.comment.Comments)
		result = append(result, discussion)
	}
	result = append(result, system...)
	slices.SortStableFunc(result, func(a, b Discussion) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return result, nil
}

// suggestions reads the changes a comment on the diff proposes. The server
// says of a comment, which can hold only one, whether it was applied.
func (c bitbucketServerComment) suggestions(thread Discussion) []Suggestion {
	if thread.Path == "" || thread.Line <= 0 || thread.OldSide {
		return nil
	}
	found := thread.suggestions(c.Text)
	for i := range found {
		found[i].Applied = c.Properties.Suggestion == "APPLIED"
	}
	return found
}

func bitbucketServerDiscussion(comment bitbucketServerComment, root string) Discussion {
	discussion := Discussion{
		ID: strconv.FormatInt(comment.ID, 10), Kind: DiscussionThread, Author: comment.Author.username(),
		AuthorAvatar: bitbucketServerAvatar(root, comment.Author.AvatarURL), Body: comment.Text,
		CreatedAt: millisTime(comment.CreatedDate),
		Resolved:  comment.ThreadResolved || comment.State == "RESOLVED",
	}
	discussion.ReplyID, discussion.CommentID = discussion.ID, discussion.ID
	if comment.Severity == "BLOCKER" {
		discussion.State = "Task"
	}
	if comment.ThreadResolver != nil {
		discussion.ResolvedBy = comment.ThreadResolver.username()
	}
	discussion.ResolvedAt = millisTime(comment.ResolvedDate)
	return discussion
}

// ---------------------------------------------------------------- facets

func (c *cliClient) bitbucketFacets(ctx context.Context, tool string) (Facets, error) {
	var people []string
	viewer := ""
	add := func(name string) {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(people, name) {
			people = append(people, name)
		}
	}
	if tool == bitbucketCloudTool {
		var user bitbucketCloudUser
		if (bitbucketCloudAdapter{c}).get(ctx, "user", &user) == nil {
			viewer = user.name()
		}
		data, err := c.bitbucketAPI(ctx, tool, "workspaces/{owner}/members?pagelen=100")
		if err != nil {
			return Facets{}, err
		}
		var members struct {
			Values []struct {
				User bitbucketCloudUser `json:"user"`
			} `json:"values"`
		}
		if json.Unmarshal(data, &members) == nil {
			for _, member := range members.Values {
				add(member.User.name())
			}
		}
	} else {
		if user, err := (bitbucketServerAdapter{c}).account(ctx); err == nil {
			viewer = user.Name
		}
		data, err := c.bitbucketAPI(ctx, tool, "rest/api/1.0/users?limit=100")
		if err != nil {
			return Facets{}, err
		}
		var users struct {
			Values []bitbucketServerUser `json:"values"`
		}
		if json.Unmarshal(data, &users) == nil {
			for _, user := range users.Values {
				add(user.Name)
			}
		}
	}
	add(viewer)
	slices.Sort(people)
	// Bitbucket has no labels.
	return Facets{People: people, Viewer: viewer}, nil
}
