package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// CountOver10000 is a display marker rather than a total: GitLab omits
// X-Total when more than ten thousand requests match.
const CountOver10000 = -1

// countStates are the listing tabs a count is reported for.
var countStates = []StateFilter{FilterOpen, FilterMerged, FilterClosed, FilterAll}

// Counter is a client that can say how many requests match a search in each
// state without listing them. States it cannot count are left out; a provider
// with no totals at all returns an empty map.
type Counter interface {
	Count(context.Context, Query) (map[StateFilter]int, error)
}

// Count asks the provider for the number of matches per state. query.State and
// query.Page are ignored.
func (c *cliClient) Count(ctx context.Context, query Query) (map[StateFilter]int, error) {
	if c == nil || c.runner == nil {
		return nil, errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	query.Page = 0
	switch tool {
	case "gh":
		return c.countGitHub(ctx, query)
	case "glab":
		return c.countGitLab(ctx, query)
	case bitbucketCloudTool:
		return c.countBitbucketCloud(ctx, query)
	}
	return nil, nil
}

// countGitHub adds up the totals of the query's searches, which share no request.
func (c *cliClient) countGitHub(ctx context.Context, query Query) (map[StateFilter]int, error) {
	totals := map[StateFilter]int{}
	for i := range query.githubSearches() {
		counts, err := c.countGitHubSearch(ctx, query, i)
		if err != nil {
			return nil, err
		}
		for state, count := range counts {
			totals[state] += count
		}
	}
	return totals, nil
}

// countGitHubSearch reads all four totals of one of the query's searches with one
// GraphQL request. gh fills {owner} and {repo} from the repository it runs in.
func (c *cliClient) countGitHubSearch(ctx context.Context, query Query, index int) (map[StateFilter]int, error) {
	args := []string{"api", "graphql", "-f", "query=query($open:String!,$merged:String!,$closed:String!,$all:String!){" +
		"open:search(query:$open,type:ISSUE){issueCount}" +
		"merged:search(query:$merged,type:ISSUE){issueCount}" +
		"closed:search(query:$closed,type:ISSUE){issueCount}" +
		"all:search(query:$all,type:ISSUE){issueCount}}"}
	qualifiers := map[StateFilter]string{
		FilterOpen: "is:open", FilterMerged: "is:merged", FilterClosed: "is:closed", FilterAll: "",
	}
	for _, state := range countStates {
		query.State = state
		search := strings.Join(strings.Fields("repo:{owner}/{repo} is:pr "+qualifiers[state]), " ")
		if rest := query.githubSearches()[index]; rest != "" {
			search += " " + rest
		}
		args = append(args, "-F", string(state)+"="+search)
	}
	output, err := c.runner.RunHostingCommand(ctx, "gh", args)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data map[string]*struct {
			IssueCount int `json:"issueCount"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(output), &response); err != nil {
		return nil, fmt.Errorf("decode GitHub pull request counts: %w", err)
	}
	counts := map[StateFilter]int{}
	for _, state := range countStates {
		if found := response.Data[string(state)]; found != nil {
			counts[state] = found.IssueCount
		}
	}
	return counts, nil
}

// countGitLab reads the X-Total header of a one-item listing per state. GitLab
// leaves the header out past 10,000 matches, reported as CountOver10000.
func (c *cliClient) countGitLab(ctx context.Context, query Query) (map[StateFilter]int, error) {
	counts := map[StateFilter]int{}
	for _, state := range countStates {
		output, err := c.runner.RunHostingCommand(ctx, "glab", []string{"api", "--include", query.gitlabEndpoint(state, 1)})
		if err != nil {
			return counts, err
		}
		if total, ok := headerTotal(output); ok {
			counts[state] = total
		} else {
			counts[state] = CountOver10000
		}
	}
	return counts, nil
}

// headerTotal finds X-Total, or Gitea's X-Total-Count, among the response headers printed before the body.
func headerTotal(output string) (int, bool) {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		name, value, found := strings.Cut(line, ":")
		if !found || !strings.EqualFold(name, "X-Total") && !strings.EqualFold(name, "X-Total-Count") {
			continue
		}
		total, err := strconv.Atoi(strings.Trim(value, " []"))
		return total, err == nil && total >= 0
	}
	return 0, false
}

func (c *cliClient) countBitbucketCloud(ctx context.Context, query Query) (map[StateFilter]int, error) {
	states := map[StateFilter][]string{
		FilterOpen: {"OPEN"}, FilterMerged: {"MERGED"}, FilterClosed: {"DECLINED", "SUPERSEDED"},
		FilterAll: {"OPEN", "MERGED", "DECLINED", "SUPERSEDED"},
	}
	counts := map[StateFilter]int{}
	for _, state := range countStates {
		values := url.Values{"state": states[state]}
		if q := bitbucketCloudQuery(query); q != "" {
			values.Set("q", q)
		}
		values.Set("pagelen", "1")
		values.Set("fields", "size")
		output, err := c.runner.RunHostingCommand(ctx, bitbucketCloudTool, []string{"api", "{repository}/pullrequests?" + values.Encode()})
		if err != nil {
			return counts, err
		}
		var response struct {
			Size *int `json:"size"`
		}
		if err := json.Unmarshal([]byte(output), &response); err != nil {
			return counts, fmt.Errorf("decode Bitbucket pull request count: %w", err)
		}
		if response.Size != nil {
			counts[state] = *response.Size
		}
	}
	return counts, nil
}
