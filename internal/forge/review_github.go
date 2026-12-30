package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// sendJSON sends one call of gh or glab with a JSON body, and decodes the
// answer into out where that is not nil. The body goes through the command's
// input, as arguments have a limit that a file or a long text is over.
func (c *cliClient) sendJSON(ctx context.Context, tool, method, endpoint string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	runner, ok := c.runner.(inputRunner)
	if !ok {
		return errors.New("this workspace cannot send the request")
	}
	args := []string{"api", "--method", method, endpoint, "--input", "-"}
	if tool == "glab" {
		args = append(args, "--header", "Content-Type: application/json")
	}
	output, err := runner.RunHostingInput(ctx, tool, args, string(data))
	if err != nil || out == nil {
		return err
	}
	if err := json.Unmarshal([]byte(output), out); err != nil {
		return fmt.Errorf("decode the hosting server's answer: %w", err)
	}
	return nil
}

type githubReviewComment struct {
	Path string `json:"path"`
	Body string `json:"body"`
	githubPlace
}

func (a githubAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	body := struct {
		Event    string                `json:"event"`
		Body     string                `json:"body,omitempty"`
		CommitID string                `json:"commit_id"`
		Comments []githubReviewComment `json:"comments,omitempty"`
	}{Body: review.Body, CommitID: review.HeadSHA}
	switch review.Verdict {
	case VerdictApprove:
		body.Event = "APPROVE"
	case VerdictChanges:
		body.Event = "REQUEST_CHANGES"
	default:
		body.Event = "COMMENT"
	}
	for _, comment := range review.Comments {
		body.Comments = append(body.Comments, githubReviewComment{comment.Line.Path, comment.Body, githubPosition(comment.Line)})
	}
	return a.c.sendJSON(ctx, "gh", http.MethodPost, githubPullPath(request.Number)+"/reviews", body, nil)
}

// withdrawnMessage is shown where a server asks why a review was dismissed.
const withdrawnMessage = "Withdrawn by the reviewer"

// ErrNoVerdict is a review to take back that is no longer there.
const ErrNoVerdict = Notice("There is no approval or request for changes of yours to take back. Refresh to see where the request stands")

// withdraw dismisses the account's last review with a verdict.
func (a githubAdapter) withdraw(ctx context.Context, request ChangeRequest, verdict Verdict) error {
	var viewer githubUser
	if err := a.get(ctx, "user", &viewer); err != nil {
		return err
	}
	path := githubPullPath(request.Number) + "/reviews"
	data, err := a.c.readPages(ctx, "gh", path+"?per_page=100")
	if err != nil {
		return err
	}
	var reviews []githubReview
	if err := json.Unmarshal(data, &reviews); err != nil {
		return fmt.Errorf("decode the reviews: %w", err)
	}
	states := map[Verdict]string{VerdictApprove: "APPROVED", VerdictChanges: "CHANGES_REQUESTED"}
	for _, review := range slices.Backward(reviews) {
		if strings.EqualFold(review.User.Login, viewer.Login) && review.State == states[verdict] {
			return a.c.run(ctx, "gh", writeAPIFields(http.MethodPut, fmt.Sprintf("%s/%d/dismissals", path, review.ID),
				[][2]string{{"message", withdrawnMessage}, {"event", "DISMISS"}}), nil)
		}
	}
	return ErrNoVerdict
}

const githubCandidatesQuery = `query($owner:String!,$name:String!,$text:String!){repository(owner:$owner,name:$name){assignableUsers(first:100,query:$text){pageInfo{hasNextPage} nodes{login name avatarUrl}}}}`

func (a githubAdapter) reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	var answer struct {
		Data struct {
			Repository struct {
				Users struct {
					PageInfo struct {
						HasNextPage bool `json:"hasNextPage"`
					} `json:"pageInfo"`
					Nodes []struct {
						Login     string `json:"login"`
						Name      string `json:"name"`
						AvatarURL string `json:"avatarUrl"`
					} `json:"nodes"`
				} `json:"assignableUsers"`
			} `json:"repository"`
		} `json:"data"`
	}
	err := a.c.run(ctx, "gh", []string{"api", "graphql", "--field", "owner={owner}", "--field", "name={repo}",
		"--raw-field", "text=" + text, "--raw-field", "query=" + githubCandidatesQuery}, &answer)
	if err != nil {
		return nil, false, err
	}
	var people []Person
	for _, user := range answer.Data.Repository.Users.Nodes {
		// GitHub refuses the author.
		if !strings.EqualFold(user.Login, request.Author) {
			name := user.Name
			if name == "" {
				name = user.Login
			}
			people = append(people, Person{Username: user.Login, Name: name, Avatar: safeWebURL(user.AvatarURL)})
		}
	}
	// Only an organization has teams, and only for who may see them.
	var teams []githubTeam
	if a.get(ctx, "repos/{owner}/{repo}/teams?per_page=100", &teams) == nil {
		var groups []Person
		for _, team := range teams {
			groups = append(groups, team.person())
		}
		people = append(people, matching(groups, text)...)
	}
	return people, answer.Data.Repository.Users.PageInfo.HasNextPage, nil
}

func (a githubAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	type reviewers struct {
		People []string `json:"reviewers"`
		Teams  []string `json:"team_reviewers"`
	}
	named := func(people []Person) reviewers {
		names := reviewers{People: []string{}, Teams: []string{}}
		for _, person := range people {
			if person.Team {
				names.Teams = append(names.Teams, person.Username)
			} else {
				names.People = append(names.People, person.Username)
			}
		}
		return names
	}
	path := githubPullPath(request.Number) + "/requested_reviewers"
	if len(change.Remove) > 0 {
		if err := a.c.sendJSON(ctx, "gh", http.MethodDelete, path, named(change.Remove), nil); err != nil {
			return err
		}
	}
	if len(change.Add) == 0 {
		return nil
	}
	var pull githubPull
	if err := a.c.sendJSON(ctx, "gh", http.MethodPost, path, named(change.Add), &pull); err != nil {
		return err
	}
	for _, person := range change.Add {
		if !person.Team && !slices.ContainsFunc(pull.RequestedReviewers, func(u githubUser) bool { return strings.EqualFold(u.Login, person.Username) }) {
			return ErrReviewerNotTaken
		}
	}
	return nil
}

func (a githubAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	var pull struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	path := githubPullPath(request.Number)
	if err := a.get(ctx, path, &pull); err != nil {
		return err
	}
	fields, err := edit.fields(pull.Title, pull.Body, "title", "body", "base")
	if err != nil || len(fields) == 0 {
		return err
	}
	return a.c.sendJSON(ctx, "gh", http.MethodPatch, path, fields, nil)
}

// fields are the parts an edit changes, by the names the server gives them.
func (e RequestEdit) fields(title, body, titleName, bodyName, targetName string) (map[string]any, error) {
	newTitle, newBody, err := e.changed(title, body)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{}
	if newTitle {
		fields[titleName] = e.Title
	}
	if newBody {
		fields[bodyName] = e.Body
	}
	if target := e.newTarget(); target != "" {
		fields[targetName] = target
	}
	return fields, nil
}

// applySuggestion commits the file as the suggestion has it. GitHub makes such
// a commit only on its own page, so the app does what that does.
func (a githubAdapter) applySuggestion(ctx context.Context, request ChangeRequest, choice SuggestionChoice) error {
	var pull githubPullState
	if err := a.get(ctx, githubPullPath(request.Number), &pull); err != nil {
		return err
	}
	switch {
	case pull.Head.Repo == nil:
		return errors.New("the repository of the source branch is gone")
	case pull.Head.SHA != choice.HeadSHA:
		return ErrSuggestionMoved
	}
	content, err := a.c.FileAt(ctx, choice.Path, choice.HeadSHA)
	if err != nil {
		return err
	}
	if content, err = choice.apply(content); err != nil {
		return err
	}
	headline, body, _ := strings.Cut(choice.message(), "\n")
	input := map[string]any{
		"branch":  map[string]any{"repositoryNameWithOwner": pull.Head.Repo.FullName, "branchName": pull.Head.Ref},
		"message": map[string]any{"headline": strings.TrimSpace(headline), "body": strings.TrimSpace(body)},
		// The server refuses where the branch has moved in between.
		"expectedHeadOid": choice.HeadSHA,
		"fileChanges":     map[string]any{"additions": []any{map[string]any{"path": choice.Path, "contents": base64Text(content)}}},
	}
	query := map[string]any{
		"query":     "mutation($input:CreateCommitOnBranchInput!){createCommitOnBranch(input:$input){commit{oid}}}",
		"variables": map[string]any{"input": input},
	}
	if err := a.c.sendJSON(ctx, "gh", http.MethodPost, "graphql", query, nil); err != nil {
		return err
	}
	a.c.settle(ctx, a, request, choice.Discussion)
	return nil
}

// settle resolves the thread of a suggestion that was applied, as the hosts'
// own pages do. The change is made either way.
func (c *cliClient) settle(ctx context.Context, a adapter, request ChangeRequest, thread Discussion) {
	if thread.Resolvable && !thread.Resolved {
		_ = a.mutate(ctx, request, Mutation{Kind: MutationResolve, Discussion: thread, Resolved: true})
	}
}
