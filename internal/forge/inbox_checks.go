package forge

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// CheckResult is what the checks of a request's latest commit come to.
type CheckResult string

const (
	// ChecksNone says there are none, or none with a verdict: skipped,
	// cancelled or waiting for somebody to start them.
	ChecksNone    CheckResult = ""
	ChecksRunning CheckResult = "running"
	ChecksPassed  CheckResult = "passed"
	ChecksFailed  CheckResult = "failed"
)

// InboxChecks is a request of the account's own with the result of its checks.
type InboxChecks struct {
	InboxItem
	Commit string
	Result CheckResult
}

// giteaChecksLimit bounds the requests read on Gitea, which takes two calls for
// each where the others answer for all of them in one.
const giteaChecksLimit = 10

// InboxChecks lists the account's own open requests, latest change first, with
// the results of their checks.
func (h RepositoryHost) InboxChecks(ctx context.Context) ([]InboxChecks, error) {
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	var items []InboxChecks
	switch tool {
	case "gh":
		items, err = h.githubInboxChecks(ctx, tool)
	case "glab":
		items, err = h.gitlabInboxChecks(ctx, tool)
	case giteaTool:
		items, err = h.giteaInboxChecks(ctx, tool)
	default:
		return nil, errNoWrite
	}
	return items, explainRepositoryAccess(err)
}

// inboxQuery sends a GraphQL query and decodes the data. A server that refuses
// a part, such as one organization's requests, answers the rest beside its
// complaint, so found says whether what came is of use.
func (h RepositoryHost) inboxQuery(ctx context.Context, tool, query string, out any, found func() bool) error {
	output, err := h.c.runner.RunHostingCommand(ctx, tool, []string{"api", "graphql", "--raw-field", "query=" + query})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	// The tool's own words can follow the answer when it fails.
	decodeErr := json.NewDecoder(strings.NewReader(output)).Decode(&answer)
	if decodeErr == nil && len(answer.Data) > 0 {
		decodeErr = json.Unmarshal(answer.Data, out)
	}
	switch {
	case decodeErr == nil && found():
		return nil
	case err != nil:
		return err
	case decodeErr != nil:
		return errors.New("decode the hosting server's answer: " + decodeErr.Error())
	case len(answer.Errors) > 0:
		return errors.New(tool + ": " + answer.Errors[0].Message)
	}
	return nil
}

func (h RepositoryHost) githubInboxChecks(ctx context.Context, tool string) ([]InboxChecks, error) {
	const query = `query{search(query:"is:pr is:open archived:false author:@me sort:updated-desc",type:ISSUE,first:50){nodes{... on PullRequest{` +
		`number title url isDraft createdAt updatedAt headRefName baseRefName isCrossRepository author{login} repository{nameWithOwner} ` +
		`commits(last:1){nodes{commit{oid statusCheckRollup{state}}}}}}}}`
	var data struct {
		Search struct {
			Nodes partialList[*struct {
				Number     int    `json:"number"`
				Title      string `json:"title"`
				URL        string `json:"url"`
				Draft      bool   `json:"isDraft"`
				CreatedAt  string `json:"createdAt"`
				UpdatedAt  string `json:"updatedAt"`
				Head       string `json:"headRefName"`
				Base       string `json:"baseRefName"`
				CrossRepo  bool   `json:"isCrossRepository"`
				Author     githubUser
				Repository struct {
					Name string `json:"nameWithOwner"`
				} `json:"repository"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							ID     string `json:"oid"`
							Rollup *struct {
								State string `json:"state"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
			}] `json:"nodes"`
		} `json:"search"`
	}
	if err := h.inboxQuery(ctx, tool, query, &data, func() bool { return data.Search.Nodes.total > 0 }); err != nil {
		return nil, err
	}
	nodes, err := data.Search.Nodes.listed(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxChecks, 0, len(nodes))
	for _, node := range nodes {
		// One the token may not see is null.
		if node == nil || node.Number == 0 {
			continue
		}
		item := InboxChecks{InboxItem: InboxItem{Repository: node.Repository.Name, ChangeRequest: ChangeRequest{
			Provider: GitHub, Number: node.Number, Title: node.Title, State: StateOpen, Draft: node.Draft, URL: safeWebURL(node.URL),
			Author: node.Author.Login, SourceBranch: node.Head, TargetBranch: node.Base, CrossRepo: node.CrossRepo,
			CreatedAt: parseTime(node.CreatedAt), UpdatedAt: parseTime(node.UpdatedAt)}}}
		if len(node.Commits.Nodes) > 0 {
			commit := node.Commits.Nodes[0].Commit
			item.Commit = commit.ID
			if commit.Rollup != nil {
				item.Result = checkResult(commit.Rollup.State)
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func (h RepositoryHost) gitlabInboxChecks(ctx context.Context, tool string) ([]InboxChecks, error) {
	const query = `query{currentUser{username authoredMergeRequests(state:opened,sort:UPDATED_DESC,first:50){nodes{` +
		`iid title webUrl draft createdAt updatedAt sourceBranch targetBranch headPipeline{sha status}}}}}`
	var data struct {
		User *struct {
			Username string `json:"username"`
			Requests struct {
				Nodes partialList[struct {
					Number    int    `json:"iid,string"`
					Title     string `json:"title"`
					URL       string `json:"webUrl"`
					Draft     bool   `json:"draft"`
					CreatedAt string `json:"createdAt"`
					UpdatedAt string `json:"updatedAt"`
					Source    string `json:"sourceBranch"`
					Target    string `json:"targetBranch"`
					Pipeline  *struct {
						Commit string `json:"sha"`
						Status string `json:"status"`
					} `json:"headPipeline"`
				}] `json:"nodes"`
			} `json:"authoredMergeRequests"`
		} `json:"currentUser"`
	}
	if err := h.inboxQuery(ctx, tool, query, &data, func() bool { return data.User != nil }); err != nil {
		return nil, err
	}
	if data.User == nil {
		// GitLab answers a stranger too, with nobody.
		return nil, &AccessError{HintSignInRejected, errors.New("glab: not signed in")}
	}
	nodes, err := data.User.Requests.Nodes.listed(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxChecks, 0, len(nodes))
	for _, node := range nodes {
		address := safeWebURL(node.URL)
		item := InboxChecks{InboxItem: InboxItem{Repository: requestRepository(address), ChangeRequest: ChangeRequest{
			Provider: GitLab, Number: node.Number, Title: node.Title, State: StateOpen, Draft: node.Draft, URL: address,
			Author: data.User.Username, SourceBranch: node.Source, TargetBranch: node.Target,
			CreatedAt: parseTime(node.CreatedAt), UpdatedAt: parseTime(node.UpdatedAt)}}}
		if node.Pipeline != nil {
			item.Commit, item.Result = node.Pipeline.Commit, checkResult(node.Pipeline.Status)
		}
		items = append(items, item)
	}
	return items, nil
}

func (h RepositoryHost) giteaInboxChecks(ctx context.Context, tool string) ([]InboxChecks, error) {
	found, err := h.giteaInbox(ctx, tool, InboxCreated)
	if err != nil {
		return nil, err
	}
	items := make([]InboxChecks, 0, min(len(found), giteaChecksLimit))
	for _, request := range found[:min(len(found), giteaChecksLimit)] {
		owner, name, ok := strings.Cut(request.Repository, "/")
		if !ok {
			continue
		}
		at := "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
		item := InboxChecks{InboxItem: request}
		var pull giteaPull
		if err := h.c.run(ctx, tool, []string{"api", at + "/pulls/" + strconv.Itoa(request.Number)}, &pull); err != nil && !misfit(err) {
			return nil, err
		}
		item.Commit = pull.Head.SHA
		if item.Commit != "" {
			var status struct {
				State    string            `json:"state"`
				Statuses []json.RawMessage `json:"statuses"`
			}
			if err := h.c.run(ctx, tool, []string{"api", at + "/commits/" + url.PathEscape(item.Commit) + "/status"}, &status); err != nil && !misfit(err) {
				return nil, err
			}
			// Without any check it says that they are pending.
			if len(status.Statuses) > 0 {
				item.Result = checkResult(status.State)
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// checkResult reads the state of GitHub's rollup, a GitLab pipeline or Gitea's
// combined status.
func checkResult(state string) CheckResult {
	switch strings.ToLower(state) {
	case "success", "warning":
		return ChecksPassed
	case "failure", "failed", "error":
		return ChecksFailed
	case "", "skipped", "manual", "canceled", "canceling", "scheduled":
		return ChecksNone
	}
	return ChecksRunning
}

// SignedIn says whether the tool has a sign-in for the server, without asking
// it. gh finds that out itself before it sends anything; glab sends the request
// all the same.
func (h RepositoryHost) SignedIn(ctx context.Context, hostname string) bool {
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil || tool != "glab" {
		return err == nil
	}
	token, err := h.c.runner.RunHostingCommand(ctx, tool, []string{"config", "get", "token", "--host", hostname})
	return err == nil && strings.TrimSpace(token) != ""
}
