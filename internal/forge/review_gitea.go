package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a giteaAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	input := giteaReviewInput{Event: "COMMENT", Body: review.Body, CommitID: review.HeadSHA}
	switch review.Verdict {
	case VerdictApprove:
		input.Event = "APPROVED"
	case VerdictChanges:
		input.Event = "REQUEST_CHANGES"
	}
	for _, comment := range review.Comments {
		if comment.Line.several() {
			return errors.New("this server takes a comment on one line only")
		}
		at := giteaReviewCommentInput{Path: comment.Line.Path, Body: comment.Body, NewPosition: comment.Line.NewLine}
		if comment.Line.NewLine <= 0 {
			at.OldPosition = comment.Line.OldLine
		}
		input.Comments = append(input.Comments, at)
	}
	args, err := giteaWrite(giteaPullPath(request.Number)+"/reviews", input)
	if err != nil {
		return err
	}
	var posted giteaReview
	if err := a.c.run(ctx, giteaTool, args, &posted); err != nil {
		return err
	}
	return a.attachReview(ctx, request, review, posted)
}

// attachReview gives a review that was posted its files. One that cannot
// have them is taken back, so that nothing is posted by half.
func (a giteaAdapter) attachReview(ctx context.Context, request ChangeRequest, review Review, posted giteaReview) error {
	own := fmt.Sprintf("%s/reviews/%d", giteaPullPath(request.Number), posted.ID)
	attach := func() error {
		if slices.ContainsFunc(review.Comments, func(c LineComment) bool { return namesFiles(ctx, c.Body) }) {
			var comments []giteaReviewComment
			if err := a.get(ctx, own+"/comments", &comments); err != nil {
				return err
			}
			for _, comment := range comments {
				if err := a.c.attachGitea(ctx, "issues/comments/"+strconv.FormatInt(comment.ID, 10), comment.Body); err != nil {
					return err
				}
			}
		}
		if !namesFiles(ctx, review.Body) {
			return nil
		}
		// A review's text is a comment too, which only the timeline names.
		texts, err := a.reviewTexts(ctx, request.Number, parseTime(posted.SubmittedAt))
		if err != nil {
			return err
		}
		text, ok := texts[posted.ID]
		if !ok {
			return errors.New("the server did not say which comment it posted")
		}
		return a.c.attachGitea(ctx, "issues/comments/"+strconv.FormatInt(text.ID, 10), review.Body)
	}
	err := attach()
	if err == nil {
		return nil
	}
	undo := a.c.run(context.WithoutCancel(ctx), giteaTool, []string{"api", "--method", http.MethodDelete, own}, nil)
	if undo != nil {
		return partlySent(len(review.Comments), true, &FilesError{Posted: true, Err: err})
	}
	return &FilesError{Err: err}
}

// reviewTexts are the comments that hold the texts of reviews, by the review's
// id, of those after since where that is given.
func (a giteaAdapter) reviewTexts(ctx context.Context, number int, since time.Time) (map[int64]giteaComment, error) {
	query := url.Values{"limit": {strconv.Itoa(giteaPageSize)}}
	if !since.IsZero() {
		query.Set("since", since.Add(-time.Minute).UTC().Format(time.RFC3339))
	}
	texts := map[int64]giteaComment{}
	for page := 1; page <= giteaTimelinePages; page++ {
		query.Set("page", strconv.Itoa(page))
		var events []struct {
			giteaComment
			Type     string `json:"type"`
			ReviewID int64  `json:"review_id"`
		}
		if err := a.get(ctx, fmt.Sprintf("{repository}/issues/%d/timeline?%s", number, query.Encode()), &events); err != nil {
			return nil, err
		}
		for _, event := range events {
			if event.Type == "review" && event.ReviewID > 0 {
				texts[event.ReviewID] = event.giteaComment
			}
		}
		if len(events) == 0 {
			break
		}
	}
	return texts, nil
}

// withdraw takes the account's verdict back: an empty review is deleted, one
// that says something is dismissed, which keeps what it says.
func (a giteaAdapter) withdraw(ctx context.Context, request ChangeRequest) error {
	var viewer giteaUser
	if err := a.get(ctx, "user", &viewer); err != nil {
		return err
	}
	reviews, err := a.reviews(ctx, request.Number)
	if err != nil {
		return err
	}
	verdict, review := giteaVerdict(reviews, viewer.Login)
	if verdict == "" {
		return ErrNoVerdict
	}
	path := fmt.Sprintf("%s/reviews/%d", giteaPullPath(request.Number), review.ID)
	if review.bare() {
		return a.c.run(ctx, giteaTool, []string{"api", "--method", http.MethodDelete, path}, nil)
	}
	return a.send(ctx, http.MethodPost, path+"/dismissals", map[string]any{"message": withdrawnMessage}, nil)
}

func (a giteaAdapter) editComment(ctx context.Context, id, body string) error {
	path := "issues/comments/" + id
	if namesFiles(ctx, body) {
		return a.c.attachGitea(ctx, path, body)
	}
	return a.send(ctx, http.MethodPatch, "{repository}/"+path, map[string]any{"body": body}, nil)
}

func (a giteaAdapter) reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	var users []giteaUser
	if err := a.get(ctx, "{repository}/reviewers", &users); err != nil {
		return nil, false, err
	}
	var people []Person
	for _, user := range users {
		// The server refuses the author.
		if !strings.EqualFold(user.Login, request.Author) {
			people = append(people, user.person())
		}
	}
	return matching(people, text), false, nil
}

func (a giteaAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	path := giteaPullPath(request.Number) + "/requested_reviewers"
	if len(change.Remove) > 0 {
		if err := a.send(ctx, http.MethodDelete, path, map[string]any{"reviewers": usernames(change.Remove)}, nil); err != nil {
			return err
		}
	}
	if len(change.Add) == 0 {
		return nil
	}
	return a.send(ctx, http.MethodPost, path, map[string]any{"reviewers": usernames(change.Add)}, nil)
}

func (a giteaAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	var pull giteaPull
	path := giteaPullPath(request.Number)
	if err := a.get(ctx, path, &pull); err != nil {
		return err
	}
	fields, err := edit.fields(pull.Title, pull.Body, "title", "body", "base")
	if err != nil || len(fields) == 0 {
		return err
	}
	if err := a.send(ctx, http.MethodPatch, path, fields, nil); err != nil {
		return err
	}
	if _, changed := fields["body"]; !changed {
		return nil
	}
	return a.c.attachGitea(ctx, fmt.Sprintf("issues/%d", request.Number), edit.Body)
}

// applySuggestion commits the file as the suggestion has it; the server itself
// knows no suggestions.
func (a giteaAdapter) applySuggestion(ctx context.Context, request ChangeRequest, choice SuggestionChoice) error {
	var pull giteaPull
	if err := a.get(ctx, giteaPullPath(request.Number), &pull); err != nil {
		return err
	}
	switch {
	case pull.Head.Repo == nil:
		return errors.New("the repository of the source branch is gone")
	case pull.Head.SHA != choice.HeadSHA:
		return ErrSuggestionMoved
	}
	data, err := a.c.api(ctx, giteaTool, "{repository}/contents/"+escapePath(choice.Path)+"?ref="+url.QueryEscape(choice.HeadSHA))
	if err != nil {
		return err
	}
	content, blob, err := decodeRepositoryFile(data)
	if err != nil {
		return err
	}
	if content, err = choice.apply(content); err != nil {
		return err
	}
	repository := "{repository}"
	if pull.Base.Repo == nil || !strings.EqualFold(pull.Head.Repo.FullName, pull.Base.Repo.FullName) {
		repository = "repos/" + escapePath(pull.Head.Repo.FullName)
	}
	// The server refuses where the file is no longer the one read.
	err = a.send(ctx, http.MethodPut, repository+"/contents/"+escapePath(choice.Path), map[string]any{
		"content": base64Text(content), "sha": blob, "branch": pull.Head.Ref, "message": choice.message(),
	}, nil)
	if err != nil {
		return err
	}
	a.c.settle(ctx, a, request, choice.Discussion)
	return nil
}
