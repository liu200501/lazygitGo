package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// A task is ticked by writing the whole text again. Each text is read once
// more before it is replaced, so that what someone else wrote is not lost.

// gitlabPlanner is the least role that edits the issues of others on GitLab.
const gitlabPlanner = 15

var taskMark = regexp.MustCompile(`\[[ xX]\]`)

// canEditIssueBody says whether viewer may change the issue's description: its
// author may, and who may write in the project. A project that cannot be read
// is taken as a no.
func (c *cliClient) canEditIssueBody(ctx context.Context, tool string, issue Issue, viewer string) bool {
	if viewer == "" || !taskMark.MatchString(issue.Body) {
		return false
	}
	if strings.EqualFold(viewer, issue.Author) {
		return true
	}
	switch tool {
	case "gh":
		var repo githubRepoSettings
		return githubAdapter{c}.get(ctx, "repos/{owner}/{repo}", &repo) == nil && repo.Permissions.Push && !repo.Archived
	case "glab":
		var project gitlabProjectSettings
		return gitlabAdapter{c}.get(ctx, gitlabProject, &project) == nil && project.level() >= gitlabPlanner && !project.Archived
	}
	var repo giteaRepoSettings
	return giteaAdapter{c}.get(ctx, "{repository}", &repo) == nil && repo.Permissions.Push && !repo.Archived
}

func (c *cliClient) EditIssueBody(ctx context.Context, issue Issue, body string) error {
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	field := "body"
	if tool == "glab" {
		field = "description"
	}
	return c.replaceText(ctx, tool, issuePath(tool, issue.Number), field, issue.Body, body)
}

func (c *cliClient) EditIssueComment(ctx context.Context, issue Issue, comment Discussion, body string) error {
	if id, err := strconv.ParseInt(comment.CommentID, 10, 64); err != nil || id <= 0 {
		return errors.New("this comment cannot be edited")
	}
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	return c.replaceText(ctx, tool, issueCommentPath(tool, issue.Number, comment.CommentID), "body", comment.Body, body)
}

// replaceText writes one text field of an issue or a comment, which has to be
// was until then.
func (c *cliClient) replaceText(ctx context.Context, tool, endpoint, field, was, body string) error {
	if body = strings.TrimSpace(body); body == "" {
		return errors.New("comment body is required")
	}
	now := map[string]any{}
	if err := c.run(ctx, tool, []string{"api", endpoint}, &now); err != nil {
		return Explain(err)
	}
	if text, _ := now[field].(string); !sameText(text, was) {
		return ErrTextChanged
	}
	method := http.MethodPatch
	if tool == "glab" {
		method = http.MethodPut
	}
	_, err := c.send(ctx, tool, method, endpoint, [][2]string{{field, body}})
	return err
}

func (a githubAdapter) commentText(ctx context.Context, _ ChangeRequest, comment Discussion) (string, error) {
	var now githubComment
	err := a.get(ctx, githubCommentPath(comment), &now)
	return now.Body, err
}

func (a gitlabAdapter) commentText(ctx context.Context, request ChangeRequest, comment Discussion) (string, error) {
	var now gitlabNote
	err := a.get(ctx, gitlabRequestPath(request.Number)+"/notes/"+comment.CommentID, &now)
	return now.Body, err
}

// commentText reads a comment on the diff from its review: the servers answer
// for one alone only when it is on the conversation.
func (a giteaAdapter) commentText(ctx context.Context, request ChangeRequest, comment Discussion) (string, error) {
	if comment.Kind != DiscussionCode {
		var now giteaComment
		err := a.get(ctx, "{repository}/issues/comments/"+comment.CommentID, &now)
		return now.Body, err
	}
	var all []giteaComment
	if err := a.get(ctx, fmt.Sprintf("%s/reviews/%s/comments", giteaPullPath(request.Number), comment.ReviewID), &all); err != nil {
		return "", err
	}
	for _, now := range all {
		if strconv.FormatInt(now.ID, 10) == comment.CommentID {
			return now.Body, nil
		}
	}
	return "", ErrTextChanged
}

func (a bitbucketCloudAdapter) commentText(ctx context.Context, request ChangeRequest, comment Discussion) (string, error) {
	var now struct {
		Content struct {
			Raw string `json:"raw"`
		} `json:"content"`
	}
	err := a.get(ctx, bitbucketCloudPath(request.Number)+"/comments/"+comment.CommentID, &now)
	return now.Content.Raw, err
}

func (a bitbucketServerAdapter) commentText(ctx context.Context, request ChangeRequest, comment Discussion) (string, error) {
	_, now, err := a.comment(ctx, request.Number, comment.CommentID)
	return now.Text, err
}

func (a gerritAdapter) commentText(context.Context, ChangeRequest, Discussion) (string, error) {
	return "", errors.New("this comment cannot be edited")
}
