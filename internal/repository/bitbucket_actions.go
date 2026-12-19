package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// bitbucketLinks reads a web link from either API: Cloud gives
// links.html.href, Data Center links.self[0].href.
type bitbucketLinks struct {
	HTML struct {
		Href string `json:"href"`
	} `json:"html"`
	Self json.RawMessage `json:"self"`
}

func (l bitbucketLinks) web() string {
	if l.HTML.Href != "" {
		return l.HTML.Href
	}
	var self []struct {
		Href string `json:"href"`
	}
	if json.Unmarshal(l.Self, &self) == nil && len(self) > 0 {
		return self[0].Href
	}
	return ""
}

// bitbucketQuote writes a string literal for Cloud's query language.
func bitbucketQuote(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func qualifiedBranch(branch string) string {
	if strings.HasPrefix(branch, "refs/") {
		return branch
	}
	return "refs/heads/" + branch
}

// openBitbucketPullRequest finds the open request whose source is branch.
func (s *gitSession) openBitbucketPullRequest(ctx context.Context, tool, branch string) (string, error) {
	var endpoint string
	if tool == BitbucketCloudTool {
		query := url.Values{
			"q":       {fmt.Sprintf(`source.branch.name = %s AND state = "OPEN"`, bitbucketQuote(branch))},
			"pagelen": {"1"},
		}
		endpoint = "{repository}/pullrequests?" + query.Encode()
	} else {
		query := url.Values{"at": {qualifiedBranch(branch)}, "direction": {"OUTGOING"}, "state": {"OPEN"}, "limit": {"1"}}
		endpoint = "{repository}/pull-requests?" + query.Encode()
	}
	output, err := s.runHosting(ctx, tool, []string{"api", endpoint})
	if err != nil {
		return "", err
	}
	var page struct {
		Values []struct {
			Links bitbucketLinks `json:"links"`
		} `json:"values"`
	}
	if json.Unmarshal([]byte(output), &page) != nil {
		return "", errors.New("bitbucket: unexpected pull request listing")
	}
	if len(page.Values) == 0 {
		return "", ErrPullRequestMissing
	}
	link := pullRequestLink(page.Values[0].Links.web())
	if link == "" {
		return "", fmt.Errorf("could not find a pull request URL for %s", branch)
	}
	return link, nil
}
