package forge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Verdict is what a review says about the request as a whole.
type Verdict string

const (
	VerdictComment Verdict = "comment"
	VerdictApprove Verdict = "approve"
	// VerdictChanges asks the author to change something first: a request for
	// changes, "needs work" on Bitbucket, a vote of -1 on Gerrit.
	VerdictChanges Verdict = "changes"
)

// LineComment is one comment on the diff.
type LineComment struct {
	Line LineTarget
	Body string
}

// Review is a verdict, what it says, and the comments on the diff that belong
// to it. They are sent together.
type Review struct {
	Verdict  Verdict
	Body     string
	Comments []LineComment
	// HeadSHA is the commit the reviewer read.
	HeadSHA string
}

// PartlySentError is a review of which only a part reached the server: the
// first Sent comments on the diff and, with Text, what it says as a whole.
type PartlySentError struct {
	Sent int
	Text bool
	Err  error
}

func (e *PartlySentError) Error() string { return e.Err.Error() }
func (e *PartlySentError) Unwrap() error { return e.Err }

// partlySent wraps err where something had reached the server before it.
func partlySent(sent int, text bool, err error) error {
	if err == nil || sent == 0 && !text {
		return err
	}
	return &PartlySentError{Sent: sent, Text: text, Err: err}
}

// ReviewerChange adds people to those asked to review a request, and takes
// others off. One who has answered and is added is asked again.
type ReviewerChange struct{ Add, Remove []Person }

// RequestEdit is a request's title, description and target branch as they
// should be. The Was fields are what the reader was shown, so that an edit made
// meanwhile by someone else is not lost. An empty Target keeps the branch.
type RequestEdit struct {
	Title, Body       string
	WasTitle, WasBody string
	Target, WasTarget string
}

// ErrEditedMeanwhile refuses an edit of a text that someone else has changed.
const ErrEditedMeanwhile = Notice("It was changed on the server meanwhile. Your text is kept: refresh, then look at the new one before you save")

// ErrTextChanged refuses to tick a task of a text that someone else has changed.
const ErrTextChanged = Notice("The text was changed on the server meanwhile. Refresh to see the new one, then try again")

// ErrReviewerNotTaken is a server that answered without an error and still did
// not list the reviewer, as GitLab Free does with more than one.
const ErrReviewerNotTaken = Notice("The server did not take every reviewer. Its plan may allow only one for each request")

// ErrReviewersNeedAccess is a server that lists nobody of who was asked, as
// GitLab does for an author who may only read the project.
const ErrReviewersNeedAccess = Notice("The server did not ask the reviewers. Your account needs more access to the project to choose them")

// change makes a change of a request through its provider's adapter, and says
// what to do where it was refused.
func (c *cliClient) change(ctx context.Context, request ChangeRequest, act func(adapter) error) error {
	a, err := c.requestAdapter(ctx, request)
	if err != nil {
		return err
	}
	return c.explainWrite(ctx, request.Provider, act(a))
}

func (c *cliClient) Review(ctx context.Context, request ChangeRequest, review Review) error {
	review.Body = strings.TrimSpace(review.Body)
	switch review.Verdict {
	case VerdictApprove:
	case VerdictChanges:
		if review.Body == "" {
			return errors.New("say what has to change")
		}
	case VerdictComment:
		if review.Body == "" && len(review.Comments) == 0 {
			return errors.New("comment body is required")
		}
	default:
		return fmt.Errorf("unsupported verdict %q", review.Verdict)
	}
	if review.HeadSHA == "" {
		return errors.New("the commit being reviewed is unknown; refresh the request")
	}
	review.Comments = slices.Clone(review.Comments)
	for i := range review.Comments {
		comment := &review.Comments[i]
		comment.Body = strings.TrimSpace(comment.Body)
		if comment.Body == "" {
			return errors.New("comment body is required")
		}
		if err := comment.Line.check(); err != nil {
			return err
		}
	}
	return c.change(ctx, request, func(a adapter) error { return a.review(ctx, request, review) })
}

// ReviewerCandidates are people who can be asked to review a request, those
// whose name has text in it where the server searches, and whether it has more.
// A request that is still being written has no number, and its author may be
// unknown.
func (c *cliClient) ReviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	a, err := c.providerAdapter(ctx, request.Provider)
	if err != nil {
		return nil, false, err
	}
	people, more, err := a.reviewerCandidates(ctx, request, strings.TrimSpace(text))
	return people, more, explainAccess(request.Provider, err)
}

func (c *cliClient) SetReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	if len(change.Add) == 0 && len(change.Remove) == 0 {
		return nil
	}
	return c.change(ctx, request, func(a adapter) error { return a.setReviewers(ctx, request, change) })
}

func (c *cliClient) EditRequest(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	edit.Title, edit.Body = strings.TrimSpace(edit.Title), strings.TrimSpace(edit.Body)
	if edit.Title == "" {
		return errors.New("a title is required")
	}
	return c.change(ctx, request, func(a adapter) error { return a.edit(ctx, request, edit) })
}

// changed says which parts an edit changes, and refuses it where the server's
// texts are no longer the ones the editor started from.
func (e RequestEdit) changed(title, body string) (newTitle, newBody bool, err error) {
	newTitle, newBody = e.Title != strings.TrimSpace(e.WasTitle), !sameText(e.Body, e.WasBody)
	if newTitle && !sameText(title, e.WasTitle) && !sameText(title, e.Title) ||
		newBody && !sameText(body, e.WasBody) && !sameText(body, e.Body) {
		return false, false, ErrEditedMeanwhile
	}
	return newTitle, newBody, nil
}

// newTarget is the branch to merge into from now on, or "" to keep the one.
func (e RequestEdit) newTarget() string {
	if e.Target == e.WasTarget {
		return ""
	}
	return e.Target
}

// usernames lists people as the server names them.
func usernames(people []Person) []string {
	names := make([]string, 0, len(people))
	for _, person := range people {
		names = append(names, person.Username)
	}
	return names
}

// matching keeps the people whose name has text in it.
func matching(people []Person, text string) []Person {
	text = strings.ToLower(text)
	return slices.DeleteFunc(people, func(p Person) bool {
		return !strings.Contains(strings.ToLower(p.Username), text) && !strings.Contains(strings.ToLower(p.Name), text)
	})
}

// sameText compares two texts as a reader would: line endings, and blank lines
// at the ends, are the server's own business.
func sameText(a, b string) bool {
	plain := func(text string) string { return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")) }
	return plain(a) == plain(b)
}
