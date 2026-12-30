package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// A list is read a page at a time, as it is scrolled: a page is asked for with
// the mark the one before gave, and never reads what came before it again.

// RequestPage is a page of requests.
type RequestPage struct {
	Items []ChangeRequest
	// Next is where the page after this one begins, or "" after the last.
	Next string
	// Undecided are the server's names of the requests whose ReviewDecision was
	// left out, as it takes GitHub longer than all the rest; ReviewDecisions
	// reads them.
	Undecided []string
	// Skipped are the numbers of the requests left out, as the app could not read
	// what the server said of them; 0 for those without a number to read.
	Skipped []int
}

// IssuePage is a page of issues, with Next and Skipped as in RequestPage.
type IssuePage struct {
	Items   []Issue
	Next    string
	Skipped []int
}

// errNoGitHubPage says GitHub's answer had no page in it.
var errNoGitHubPage = errors.New("GitHub's answer has no list")

// numberedPage is a mark for servers that number their pages. It keeps the size
// of the first page, which the numbers count in.
func numberedPage(after string, limit int) (page, size int) {
	number, length, _ := strings.Cut(after, ":")
	page, _ = strconv.Atoi(number)
	size, _ = strconv.Atoi(length)
	if page <= 0 || size <= 0 {
		return 1, limit
	}
	return page, size
}

func numberedMark(page, size int) string { return strconv.Itoa(page) + ":" + strconv.Itoa(size) }

func numberedAfter(after string) bool {
	number, _, found := strings.Cut(after, ":")
	_, err := strconv.Atoi(number)
	return found && err == nil
}

// SearchPage reads the page of about limit requests that begins at after, which
// is "" for the first. A server that numbers its pages gives all of them the
// size of the first.
func (c *cliClient) SearchPage(ctx context.Context, query Query, after string, limit int) (RequestPage, error) {
	if c == nil || c.runner == nil {
		return RequestPage{}, errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return RequestPage{}, err
	}
	if tool == "gh" && !numberedAfter(after) {
		page, err := c.githubRequestPage(ctx, query, after, limit)
		if err == nil || after != "" || ctx.Err() != nil {
			return page, err
		}
		// An old GitHub Enterprise may not know all that was asked for. gh asks
		// for what the server has, and says best what else is wrong.
	}
	number, size := numberedPage(after, limit)
	query.Page = number
	ctx, skipped := withSkipped(ctx)
	items, err := c.Search(ctx, query, size)
	if err != nil {
		return RequestPage{}, err
	}
	page := RequestPage{Items: items, Skipped: skipped.list()}
	if len(items)+skipped.count() >= size {
		page.Next = numberedMark(number+1, size)
	}
	return page, nil
}

// githubSearchPlace is how far one of a query's searches was read.
type githubSearchPlace struct {
	Cursor string `json:"c,omitempty"`
	Done   bool   `json:"d,omitempty"`
}

const githubPageQuery = `query($search:String!,$first:Int!,$after:String){search(type:ISSUE,query:$search,first:$first,after:$after){` +
	`pageInfo{hasNextPage} edges{cursor node{...on PullRequest{id number title state isDraft url author{__typename login} ` +
	`headRefName baseRefName headRepository{name} headRepositoryOwner{login} isCrossRepository createdAt updatedAt mergedAt closedAt ` +
	`labels(first:30){nodes{name color}}}}}}}`

type githubRequestNode struct {
	githubRequest
	ID     string `json:"id"`
	Author struct {
		Kind  string `json:"__typename"`
		Login string `json:"login"`
	} `json:"author"`
	Labels struct {
		Nodes []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"nodes"`
	} `json:"labels"`
}

func (n githubRequestNode) changeRequest() ChangeRequest {
	item := n.githubRequest
	item.Author.Login = n.Author.Login
	if n.Author.Kind == "Bot" {
		item.Author.Login = "app/" + n.Author.Login // as gh names them
	}
	request := item.changeRequest()
	for _, label := range n.Labels.Nodes {
		request.addLabel(label.Name, label.Color, "")
	}
	return request
}

// githubRequestPage reads a page of each of the query's searches from where the
// last page left it, and takes the first limit of them in the list's order.
func (c *cliClient) githubRequestPage(ctx context.Context, query Query, after string, limit int) (RequestPage, error) {
	state := map[StateFilter]string{FilterOpen: "is:open", FilterMerged: "is:merged", FilterClosed: "is:closed"}[query.State]
	searches := query.githubSearches()
	places := make([]githubSearchPlace, len(searches))
	if after != "" {
		if err := json.Unmarshal([]byte(after), &places); err != nil || len(places) != len(searches) {
			return RequestPage{}, errors.New("this page belongs to another list")
		}
	}
	type found struct {
		search  int
		cursor  string
		id      string
		request ChangeRequest
		// skipped is one that could not be read, but for its number.
		skipped bool
		number  int
	}
	read, more, errs := make([][]found, len(searches)), make([]bool, len(searches)), make([]error, len(searches))
	readSearch := func(i int, search string) error {
		args := []string{"api", "graphql", "--raw-field", "query=" + githubPageQuery, "--field", "first=" + strconv.Itoa(limit),
			"--field", "search=" + strings.Join(strings.Fields("repo:{owner}/{repo} is:pr "+state+" "+search), " ")}
		if places[i].Cursor != "" {
			args = append(args, "--raw-field", "after="+places[i].Cursor)
		}
		output, err := c.runner.RunHostingCommand(ctx, "gh", args)
		if err != nil {
			return err
		}
		var answer struct {
			Data struct {
				Search *struct {
					PageInfo struct {
						HasNextPage bool `json:"hasNextPage"`
					} `json:"pageInfo"`
					Edges []struct {
						Cursor string          `json:"cursor"`
						Node   json.RawMessage `json:"node"`
					} `json:"edges"`
				} `json:"search"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(output), &answer); err != nil {
			return fmt.Errorf("decode GitHub pull requests: %w", err)
		}
		if answer.Data.Search == nil {
			return errNoGitHubPage
		}
		more[i] = answer.Data.Search.PageInfo.HasNextPage
		var misfit error
		readable := 0
		for _, edge := range answer.Data.Search.Edges {
			var node githubRequestNode
			item := found{search: i, cursor: edge.Cursor}
			if err := json.Unmarshal(edge.Node, &node); err == nil {
				readable++
				item.id, item.request = node.ID, node.changeRequest()
			} else {
				// It is given the times of the one after it below, to keep its place in
				// the order: the cursor has to pass it.
				misfit = err
				item.skipped = true
				item.number, _ = entryNumber(edge.Node)
			}
			read[i] = append(read[i], item)
		}
		for n := range read[i] {
			if at := &read[i][n]; at.skipped {
				near := slices.IndexFunc(read[i][n:], func(f found) bool { return !f.skipped })
				if near >= 0 {
					at.request.CreatedAt, at.request.UpdatedAt = read[i][n+near].request.CreatedAt, read[i][n+near].request.UpdatedAt
				} else if n > 0 {
					at.request.CreatedAt, at.request.UpdatedAt = read[i][n-1].request.CreatedAt, read[i][n-1].request.UpdatedAt
				}
			}
		}
		if misfit != nil && readable == 0 && len(answer.Data.Search.Edges) > 1 {
			return fmt.Errorf("decode GitHub pull requests: %w", misfit)
		}
		return nil
	}
	var reads safego.Group
	for i, search := range searches {
		if !places[i].Done {
			reads.Go(func() { errs[i] = readSearch(i, search) })
		}
	}
	if err := cmp.Or(reads.Wait(), errors.Join(errs...)); err != nil {
		return RequestPage{}, err
	}
	all := slices.Concat(read...)
	if len(searches) > 1 {
		field, direction := query.sortValues()
		slices.SortStableFunc(all, func(x, y found) int {
			order := x.request.UpdatedAt.Compare(y.request.UpdatedAt)
			if field == SortCreated {
				order = x.request.CreatedAt.Compare(y.request.CreatedAt)
			}
			if direction == SortDescending {
				order = -order
			}
			return order
		})
	}
	taken := min(limit, len(all))
	var page RequestPage
	for _, item := range all[:taken] {
		places[item.search].Cursor = item.cursor
		if item.skipped {
			page.Skipped = JoinSkipped(page.Skipped, []int{item.number})
		} else if item.request.Number > 0 {
			page.Items = append(page.Items, item.request)
			page.Undecided = append(page.Undecided, item.id)
		}
	}
	left := make([]bool, len(searches))
	for _, item := range all[taken:] {
		left[item.search] = true
	}
	next := false
	for i := range places {
		places[i].Done = places[i].Done || !left[i] && !more[i]
		next = next || !places[i].Done
	}
	if next {
		mark, err := json.Marshal(places)
		if err != nil {
			return RequestPage{}, err
		}
		page.Next = string(mark)
	}
	return page, nil
}

// ReviewDecisions reads what the reviewers said of the requests a page left
// undecided, by their numbers.
func (c *cliClient) ReviewDecisions(ctx context.Context, undecided []string) (map[int]string, error) {
	if len(undecided) == 0 {
		return nil, nil
	}
	args := []string{"api", "graphql", "--raw-field", "query=query($ids:[ID!]!){nodes(ids:$ids){...on PullRequest{number reviewDecision}}}"}
	for _, id := range undecided {
		args = append(args, "--raw-field", "ids[]="+id)
	}
	output, err := c.runner.RunHostingCommand(ctx, "gh", args)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Data struct {
			Nodes []struct {
				Number   int    `json:"number"`
				Decision string `json:"reviewDecision"`
			} `json:"nodes"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return nil, fmt.Errorf("decode GitHub reviews: %w", err)
	}
	decisions := make(map[int]string, len(answer.Data.Nodes))
	for _, node := range answer.Data.Nodes {
		decisions[node.Number] = normalizeWords(node.Decision)
	}
	return decisions, nil
}

// ListIssuePage reads the page of about limit issues that begins at after, as
// SearchPage does for requests.
func (c *cliClient) ListIssuePage(ctx context.Context, query IssueQuery, after string, limit int) (IssuePage, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return IssuePage{}, err
	}
	if tool == "gh" && !numberedAfter(after) {
		page, err := c.githubIssuePage(ctx, query, after, limit)
		if err == nil || after != "" || ctx.Err() != nil {
			return page, err
		}
	}
	number, size := numberedPage(after, limit)
	ctx, skipped := withSkipped(ctx)
	items, full, err := c.readIssuePage(ctx, tool, query, number, size)
	if err != nil {
		return IssuePage{}, err
	}
	page := IssuePage{Items: items, Skipped: skipped.list()}
	if full {
		page.Next = numberedMark(number+1, size)
	}
	return page, nil
}

const githubIssueFields = `pageInfo{hasNextPage endCursor} nodes{...on Issue{number title body state url author{__typename login avatarUrl} ` +
	`assignees(first:10){nodes{login name avatarUrl}} comments{totalCount} createdAt updatedAt closedAt ` +
	`labels(first:30){nodes{name color}} milestone{number title}}}`

type githubIssueNode struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	State     string `json:"state"`
	URL       string `json:"url"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	ClosedAt  string `json:"closedAt"`
	Author    struct {
		Kind      string `json:"__typename"`
		Login     string `json:"login"`
		AvatarURL string `json:"avatarUrl"`
	} `json:"author"`
	Assignees struct {
		Nodes []struct {
			Login     string `json:"login"`
			Name      string `json:"name"`
			AvatarURL string `json:"avatarUrl"`
		} `json:"nodes"`
	} `json:"assignees"`
	Comments struct {
		Total int `json:"totalCount"`
	} `json:"comments"`
	Labels struct {
		Nodes []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"nodes"`
	} `json:"labels"`
	Milestone *issueMilestone `json:"milestone"`
}

func (n githubIssueNode) issue() Issue {
	w := githubIssue{
		Number: n.Number, Title: n.Title, Body: n.Body, State: n.State, HTMLURL: n.URL, Comments: n.Comments.Total,
		CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, ClosedAt: n.ClosedAt, Milestone: n.Milestone,
	}
	w.User.Login, w.User.AvatarURL = n.Author.Login, n.Author.AvatarURL
	if n.Author.Kind == "Bot" {
		w.User.Login += "[bot]" // as an issue read by itself names them
	}
	for _, person := range n.Assignees.Nodes {
		w.Assignees = append(w.Assignees, githubUser{Login: person.Login, AvatarURL: person.AvatarURL})
	}
	issue := w.issue()
	for _, label := range n.Labels.Nodes {
		issue.addLabel(label.Name, label.Color, "")
	}
	return issue
}

// githubIssuePage asks for issues alone: the plain list has the pull requests
// among them, which leave a page half empty.
func (c *cliClient) githubIssuePage(ctx context.Context, query IssueQuery, after string, limit int) (IssuePage, error) {
	args := []string{"api", "graphql", "--field", "first=" + strconv.Itoa(limit)}
	if after != "" {
		args = append(args, "--raw-field", "after="+after)
	}
	field, direction := query.githubOrder()
	if query.narrowed() {
		// Only the search looks into the text, and knows every filter.
		args = append(args, "--field", "search=repo:{owner}/{repo} sort:"+field+"-"+direction+" "+query.githubIssueSearch(),
			"--raw-field", "query=query($search:String!,$first:Int!,$after:String){list:search(type:ISSUE,query:$search,first:$first,after:$after){"+
				githubIssueFields+"}}")
	} else {
		order := map[SortField]string{SortCreated: "CREATED_AT", SortComments: "COMMENTS"}
		by, _ := query.sorted(GitHub)
		states := cmp.Or(map[StateFilter]string{FilterClosed: "CLOSED", FilterAll: "OPEN,CLOSED"}[query.State], "OPEN")
		args = append(args, "--field", "owner={owner}", "--field", "name={repo}",
			"--raw-field", "query=query($owner:String!,$name:String!,$first:Int!,$after:String){repository(owner:$owner,name:$name){"+
				"list:issues(first:$first,after:$after,states:["+states+"],orderBy:{field:"+cmp.Or(order[by], "UPDATED_AT")+",direction:"+strings.ToUpper(direction)+"}){"+githubIssueFields+"}}}")
	}
	output, err := c.runner.RunHostingCommand(ctx, "gh", args)
	if err != nil {
		return IssuePage{}, fmt.Errorf("load issues: %w", err)
	}
	type list struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes json.RawMessage `json:"nodes"`
	}
	var answer struct {
		Data struct {
			List       *list `json:"list"`
			Repository struct {
				List *list `json:"list"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return IssuePage{}, fmt.Errorf("decode issues: %w", err)
	}
	read := cmp.Or(answer.Data.List, answer.Data.Repository.List)
	if read == nil {
		return IssuePage{}, errNoGitHubPage
	}
	ctx, skipped := withSkipped(ctx)
	nodes, _, err := decodeList[githubIssueNode](ctx, read.Nodes)
	if err != nil {
		return IssuePage{}, fmt.Errorf("decode issues: %w", err)
	}
	page := IssuePage{Skipped: skipped.list()}
	for _, node := range nodes {
		if node.Number > 0 {
			page.Items = append(page.Items, node.issue())
		}
	}
	if read.PageInfo.HasNextPage && read.PageInfo.EndCursor != after {
		page.Next = read.PageInfo.EndCursor
	}
	return page, nil
}
