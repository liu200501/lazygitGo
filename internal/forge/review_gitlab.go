package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrNoPlaceToRequest is a request for changes GitLab would not record: it
// takes one only from a reviewer, and its free plan has one reviewer.
const ErrNoPlaceToRequest = Notice("GitLab takes a request for changes only from a reviewer, and its free plan allows one, who is someone else here. Send your review as a comment, or take the other reviewer off first")

// graphql sends a query about the request, whose $project and $number it
// fills where the query has them, and decodes the data. GitLab answers its
// refusals without a failure.
func (a gitlabAdapter) graphql(ctx context.Context, project string, number int, query string, out any) error {
	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	args := []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "project=" + project}
	if strings.Contains(query, "$number") {
		args = append(args, "--raw-field", "number="+strconv.Itoa(number))
	}
	err := a.c.run(ctx, "glab", args, &answer)
	if err != nil {
		return err
	}
	if len(answer.Errors) > 0 {
		var words []string
		for _, refusal := range answer.Errors {
			words = append(words, refusal.Message)
		}
		return errors.New("glab: " + strings.Join(words, "; "))
	}
	return json.Unmarshal(answer.Data, out)
}

// projectPath is the project's full name, which GraphQL asks for.
func (a gitlabAdapter) projectPath(ctx context.Context) (string, error) {
	var project gitlabProjectSettings
	if err := a.get(ctx, gitlabProject, &project); err != nil {
		return "", err
	}
	return project.Path, nil
}

// changeReviewers adds or removes reviewers and returns who is one then.
func (a gitlabAdapter) changeReviewers(ctx context.Context, project string, number int, mode string, names []string) ([]string, error) {
	list, err := json.Marshal(names)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Set struct {
			Errors       []string `json:"errors"`
			MergeRequest struct {
				Reviewers struct {
					Nodes []gitlabUser `json:"nodes"`
				} `json:"reviewers"`
			} `json:"mergeRequest"`
		} `json:"mergeRequestSetReviewers"`
	}
	query := fmt.Sprintf("mutation($project:ID!,$number:String!){mergeRequestSetReviewers(input:{projectPath:$project,iid:$number,reviewerUsernames:%s,operationMode:%s}){errors mergeRequest{reviewers{nodes{username}}}}}", list, mode)
	if err := a.graphql(ctx, project, number, query, &answer); err != nil {
		return nil, err
	}
	if len(answer.Set.Errors) > 0 {
		return nil, errors.New("glab: " + strings.Join(answer.Set.Errors, "; "))
	}
	var listed []string
	for _, user := range answer.Set.MergeRequest.Reviewers.Nodes {
		listed = append(listed, strings.ToLower(user.Username))
	}
	return listed, nil
}

func (a gitlabAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	project, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	// First who leaves: where there is place for one, that makes it.
	if len(change.Remove) > 0 {
		if _, err := a.changeReviewers(ctx, project, request.Number, "REMOVE", usernames(change.Remove)); err != nil {
			return err
		}
	}
	if len(change.Add) == 0 {
		return nil
	}
	var merge gitlabMergeRequest
	if err := a.get(ctx, gitlabRequestPath(request.Number), &merge); err != nil {
		return err
	}
	var added []Person
	for _, person := range change.Add {
		i := slices.IndexFunc(merge.Reviewers, func(u gitlabUser) bool { return strings.EqualFold(u.Username, person.Username) })
		if i < 0 {
			added = append(added, person)
		} else if err := a.askAgain(ctx, project, request.Number, merge.Reviewers[i]); err != nil {
			return err
		}
	}
	if len(added) == 0 {
		return nil
	}
	listed, err := a.changeReviewers(ctx, project, request.Number, "APPEND", usernames(added))
	if err != nil {
		return err
	}
	if len(listed) == 0 {
		return ErrReviewersNeedAccess
	}
	for _, person := range added {
		if !slices.Contains(listed, strings.ToLower(person.Username)) {
			return ErrReviewerNotTaken
		}
	}
	return nil
}

func (a gitlabAdapter) reviewerCandidates(ctx context.Context, _ ChangeRequest, text string) ([]Person, bool, error) {
	query := url.Values{"per_page": {"100"}, "state": {"active"}}
	if text != "" {
		query.Set("query", text)
	}
	var members []gitlabUser
	if err := a.get(ctx, gitlabProject+"/members/all?"+query.Encode(), &members); err != nil {
		return nil, false, err
	}
	var people []Person
	for _, member := range members {
		if member.State == "" || member.State == "active" {
			people = append(people, member.person())
		}
	}
	return people, len(members) == 100, nil
}

// review posts the comments and the text together, as the notes of a review,
// and then says the verdict. What could refuse it is asked first, so that
// nothing is posted by half.
func (a gitlabAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	path, project := gitlabRequestPath(request.Number), ""
	if review.Verdict != VerdictComment {
		var merge gitlabState
		if err := a.get(ctx, path, &merge); err != nil {
			return err
		}
		if merge.SHA != review.HeadSHA {
			return ErrHeadMoved
		}
	}
	if review.Verdict == VerdictChanges {
		var err error
		if project, err = a.becomeReviewer(ctx, request.Number); err != nil {
			return err
		}
	}
	if err := a.postNotes(ctx, request, review); err != nil {
		return err
	}
	var err error
	switch review.Verdict {
	case VerdictApprove:
		err = a.mutate(ctx, request, Mutation{Kind: MutationApprove, HeadSHA: review.HeadSHA})
	case VerdictChanges:
		err = a.act(ctx, project, request.Number, "mergeRequestRequestChanges", "")
	}
	return partlySent(len(review.Comments), review.Body != "", err)
}

// ErrNoChangeRequests is a GitLab older than requests for changes.
const ErrNoChangeRequests = Notice("This GitLab server is too old to record a request for changes. Send your review as a comment")

// becomeReviewer puts the account among the reviewers where it is not yet.
func (a gitlabAdapter) becomeReviewer(ctx context.Context, number int) (project string, err error) {
	if project, err = a.projectPath(ctx); err != nil {
		return "", err
	}
	// No request has the number 0: this only tells whether the server knows
	// the word, before anything is changed.
	if gitlabUnknownWord(a.act(ctx, project, 0, "mergeRequestRequestChanges", "")) {
		return "", ErrNoChangeRequests
	}
	var viewer gitlabUser
	if err := a.get(ctx, "user", &viewer); err != nil {
		return "", err
	}
	var merge gitlabMergeRequest
	if err := a.get(ctx, gitlabRequestPath(number), &merge); err != nil {
		return "", err
	}
	if slices.ContainsFunc(merge.Reviewers, func(u gitlabUser) bool { return u.Username == viewer.Username }) {
		return project, nil
	}
	listed, err := a.changeReviewers(ctx, project, number, "APPEND", []string{viewer.Username})
	if err == nil && !slices.Contains(listed, strings.ToLower(viewer.Username)) {
		err = ErrNoPlaceToRequest
	}
	return project, err
}

// gitlabUnknownWord says the server's edition or version has no such call.
func gitlabUnknownWord(err error) bool {
	return err != nil && strings.Contains(err.Error(), "doesn't exist on type")
}

// askAgain has a reviewer asked once more, which drops what they answered.
func (a gitlabAdapter) askAgain(ctx context.Context, project string, number int, reviewer gitlabUser) error {
	return a.act(ctx, project, number, "mergeRequestReviewerRereview", fmt.Sprintf(`,userId:"gid://gitlab/User/%d"`, reviewer.ID))
}

// withdrawChanges drops the account's request for changes. That is a part of
// GitLab's paid plans: elsewhere the account is asked once more.
func (a gitlabAdapter) withdrawChanges(ctx context.Context, number int) error {
	project, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	err = a.act(ctx, project, number, "mergeRequestDestroyRequestedChanges", "")
	if !gitlabUnknownWord(err) && (err == nil || !strings.Contains(err.Error(), "Invalid license")) {
		return err
	}
	var viewer gitlabUser
	if err := a.get(ctx, "user", &viewer); err != nil {
		return err
	}
	return a.askAgain(ctx, project, number, viewer)
}

// act runs a GraphQL mutation about the request that answers only with what
// was wrong. more is input beside the request's own.
func (a gitlabAdapter) act(ctx context.Context, project string, number int, mutation, more string) error {
	var answer map[string]struct {
		Errors []string `json:"errors"`
	}
	query := fmt.Sprintf("mutation($project:ID!,$number:String!){%s(input:{projectPath:$project,iid:$number%s}){errors}}", mutation, more)
	if err := a.graphql(ctx, project, number, query, &answer); err != nil {
		return err
	}
	if refusals := answer[mutation].Errors; len(refusals) > 0 {
		return errors.New("glab: " + strings.Join(refusals, "; "))
	}
	return nil
}

// postNotes posts what a review says.
func (a gitlabAdapter) postNotes(ctx context.Context, request ChangeRequest, review Review) error {
	notes := make([]Mutation, 0, len(review.Comments)+1)
	for _, comment := range review.Comments {
		notes = append(notes, Mutation{Kind: MutationLineComment, Body: comment.Body, Line: comment.Line})
	}
	if review.Body != "" {
		notes = append(notes, Mutation{Kind: MutationComment, Body: review.Body})
	}
	if len(notes) > 1 {
		drafts := gitlabRequestPath(request.Number) + "/draft_notes"
		var earlier []struct{}
		err := a.get(ctx, drafts, &earlier)
		if err == nil {
			return a.publishNotes(ctx, drafts, notes, len(review.Comments), len(earlier) > 0)
		}
		if !serverLacks(err) {
			return err
		}
		// A server older than drafts takes them one by one.
	}
	for i, note := range notes {
		if err := a.mutate(ctx, request, note); err != nil {
			return partlySent(min(i, len(review.Comments)), false, err)
		}
	}
	return nil
}

// publishNotes makes drafts of the notes and publishes them, at once where the
// account has no drafts of its own waiting there.
func (a gitlabAdapter) publishNotes(ctx context.Context, drafts string, notes []Mutation, comments int, others bool) error {
	var ids []string
	discard := func() {
		for _, id := range ids {
			_ = a.c.run(context.WithoutCancel(ctx), "glab", []string{"api", "--method", http.MethodDelete, drafts + "/" + id}, nil)
		}
	}
	for _, note := range notes {
		args := writeAPIArgs(drafts, "note", note.Body)
		if note.Kind == MutationLineComment {
			position, err := gitlabPosition(note.Line)
			if err != nil {
				discard()
				return err
			}
			args = append(args, "--field", "position="+position)
		}
		var draft struct {
			ID int64 `json:"id"`
		}
		err := a.c.run(ctx, "glab", args, &draft)
		if err == nil && draft.ID <= 0 {
			err = errors.New("the server did not say which draft it made")
		}
		if err != nil {
			discard()
			return err
		}
		ids = append(ids, strconv.FormatInt(draft.ID, 10))
	}
	if !others {
		err := a.c.run(ctx, "glab", []string{"api", "--method", http.MethodPost, drafts + "/bulk_publish"}, nil)
		if err != nil {
			discard()
		}
		return err
	}
	for i := range notes {
		if err := a.c.run(ctx, "glab", []string{"api", "--method", http.MethodPut, drafts + "/" + ids[0] + "/publish"}, nil); err != nil {
			discard()
			return partlySent(min(i, comments), false, err)
		}
		ids = ids[1:]
	}
	return nil
}

func (a gitlabAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	var merge struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	path := gitlabRequestPath(request.Number)
	if err := a.get(ctx, path, &merge); err != nil {
		return err
	}
	fields, err := edit.fields(merge.Title, merge.Description, "title", "description", "target_branch")
	if err != nil || len(fields) == 0 {
		return err
	}
	return a.c.sendJSON(ctx, "glab", http.MethodPut, path, fields, nil)
}

func (a gitlabAdapter) applySuggestion(ctx context.Context, _ ChangeRequest, choice SuggestionChoice) error {
	if id, err := strconv.ParseInt(choice.ID, 10, 64); err != nil || id <= 0 {
		return errors.New("GitLab did not recognize this suggestion")
	}
	args := []string{"api", "--method", http.MethodPut, "suggestions/" + choice.ID + "/apply"}
	if choice.Message != "" {
		args = append(args, "--raw-field", "commit_message="+choice.Message)
	}
	return a.c.run(ctx, "glab", args, nil)
}

// gitlabRebaseWait bounds how long an update of the branch is watched. It is a
// variable for tests.
var gitlabRebaseWait, gitlabRebasePause = 90 * time.Second, time.Second

// rebase has GitLab rebase the source branch, and waits for how it went.
func (a gitlabAdapter) rebase(ctx context.Context, path string) error {
	if err := a.c.run(ctx, "glab", []string{"api", "--method", http.MethodPut, path + "/rebase"}, nil); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, gitlabRebaseWait)
	defer cancel()
	for {
		var merge struct {
			Rebasing bool   `json:"rebase_in_progress"`
			Error    string `json:"merge_error"`
		}
		if err := a.get(ctx, path+"?include_rebase_in_progress=true", &merge); err != nil {
			return err
		}
		if !merge.Rebasing {
			if merge.Error != "" {
				return errors.New("glab: " + merge.Error)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(gitlabRebasePause):
		}
	}
}
