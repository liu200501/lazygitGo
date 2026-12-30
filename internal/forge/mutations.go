package forge

import (
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type MutationKind string

const (
	MutationComment     MutationKind = "comment"
	MutationReply       MutationKind = "reply"
	MutationLineComment MutationKind = "line-comment"
	MutationResolve     MutationKind = "resolve"
	MutationApprove     MutationKind = "approve"
	// MutationWithdraw takes back the account's own approval, or its request
	// for changes.
	MutationWithdraw MutationKind = "withdraw"
	// MutationDelete removes the one comment Discussion.CommentID names, and
	// MutationEdit gives it another text.
	MutationDelete MutationKind = "delete"
	MutationEdit   MutationKind = "edit"
)

// Mutation describes one review-side effect without exposing provider command
// syntax. Discussion is required for replies and thread resolution.
type Mutation struct {
	Kind       MutationKind
	Body       string
	Discussion Discussion
	Resolved   bool
	Line       LineTarget
	HeadSHA    string
	// Verdict is the one to take back.
	Verdict Verdict
	// WasBody is what the reader was shown of a comment that is edited without
	// a look at it in a box. The edit is refused when the server has another
	// text by now. It is empty where that does not matter.
	WasBody string
}

// LineTarget is what a comment on the diff is about. A line is numbered on
// both sides, with 0 for the one it is not on.
type LineTarget struct {
	Path         string
	PreviousPath string
	OldLine      int
	NewLine      int
	// StartOldLine and StartNewLine are the first line of a comment on several,
	// whose last one is above; both are 0 for a comment on one.
	StartOldLine int
	StartNewLine int
	// Patch is the file's diff as the request's detail gave it, for the servers
	// that name a line by its place there.
	Patch    string
	BaseSHA  string
	StartSHA string
	HeadSHA  string
}

// several says the comment is on more than one line.
func (l LineTarget) several() bool { return l.StartOldLine > 0 || l.StartNewLine > 0 }

// oldSide says the comment is on lines as the old version numbers them: one
// that only it has, or several that begin or end with such.
func (l LineTarget) oldSide() bool { return l.NewLine <= 0 || l.several() && l.StartNewLine <= 0 }

// span is the first and the last line on the side the comment is on.
func (l LineTarget) span() (first, last int) {
	first, last = l.StartNewLine, l.NewLine
	if l.oldSide() {
		first, last = l.StartOldLine, l.OldLine
	}
	if !l.several() {
		first = last
	}
	return first, last
}

// check says a target names a line, or lines of one side in order.
func (l LineTarget) check() error {
	first, last := l.span()
	if strings.TrimSpace(l.Path) == "" || last <= 0 {
		return errors.New("a file and line are required")
	}
	if first <= 0 || first > last {
		return errors.New("the first line of the comment is not before its last one")
	}
	return nil
}

func (c *cliClient) Mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	if c == nil || c.runner == nil {
		return errors.New("forge command runner is unavailable")
	}
	if request.Number <= 0 {
		return errors.New("change request number is required")
	}
	switch mutation.Kind {
	case MutationComment, MutationReply, MutationLineComment, MutationEdit:
		mutation.Body = strings.TrimSpace(mutation.Body)
		if mutation.Body == "" {
			return errors.New("comment body is required")
		}
	}
	if mutation.Kind == MutationLineComment {
		if err := mutation.Line.check(); err != nil {
			return err
		}
	}
	if mutation.Kind == MutationDelete || mutation.Kind == MutationEdit {
		if id, err := strconv.ParseInt(mutation.Discussion.CommentID, 10, 64); err != nil || id <= 0 || request.Provider == Gerrit {
			if mutation.Kind == MutationEdit {
				return errors.New("this comment cannot be edited")
			}
			return errors.New("this comment cannot be deleted")
		}
	}
	return c.change(ctx, request, func(a adapter) error {
		if mutation.Kind == MutationEdit && mutation.WasBody != "" {
			now, err := a.commentText(ctx, request, mutation.Discussion)
			if err != nil {
				return err
			}
			if !sameText(now, mutation.WasBody) {
				return ErrTextChanged
			}
		}
		return a.mutate(ctx, request, mutation)
	})
}

func (a githubAdapter) mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	if mutation.Kind == MutationWithdraw {
		return a.withdraw(ctx, request, mutation.Verdict)
	}
	args, err := githubMutationArgs(request, mutation)
	if err != nil {
		return err
	}
	return a.c.run(ctx, "gh", args, nil)
}

func (a gitlabAdapter) mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	if mutation.Kind == MutationWithdraw && mutation.Verdict == VerdictChanges {
		return a.withdrawChanges(ctx, request.Number)
	}
	args, err := gitlabMutationArgs(request, mutation)
	if err != nil {
		return err
	}
	return a.c.run(ctx, "glab", args, nil)
}

func (a giteaAdapter) mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	switch mutation.Kind {
	case MutationDelete:
		return a.c.deleteGiteaComment(ctx, request, mutation.Discussion)
	case MutationEdit:
		return a.editComment(ctx, mutation.Discussion.CommentID, mutation.Body)
	case MutationWithdraw:
		return a.withdraw(ctx, request)
	}
	args, err := giteaMutationArgs(request, mutation)
	if err != nil {
		return err
	}
	output, err := a.c.runner.RunHostingCommand(ctx, giteaTool, args)
	if err != nil {
		return err
	}
	switch mutation.Kind {
	case MutationComment, MutationReply, MutationLineComment:
		kind := DiscussionGeneral
		if mutation.Kind == MutationLineComment || mutation.Kind == MutationReply && mutation.Discussion.Kind == DiscussionCode {
			kind = DiscussionCode
		}
		return a.c.attachGiteaComment(ctx, request, kind, output, mutation.Body)
	}
	return nil
}

// githubCommentPath is the address of a comment. Those on the diff and on the
// conversation are different objects.
func githubCommentPath(comment Discussion) string {
	kind := "issues"
	if comment.Kind == DiscussionCode {
		kind = "pulls"
	}
	return "repos/{owner}/{repo}/" + kind + "/comments/" + comment.CommentID
}

func githubMutationArgs(request ChangeRequest, mutation Mutation) ([]string, error) {
	base := fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", request.Number)
	switch mutation.Kind {
	case MutationDelete, MutationEdit:
		endpoint := githubCommentPath(mutation.Discussion)
		if mutation.Kind == MutationEdit {
			return writeAPIArgsMethod("PATCH", endpoint, "body", mutation.Body), nil
		}
		return []string{"api", "--method", "DELETE", endpoint}, nil
	case MutationComment:
		return writeAPIArgs(fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", request.Number), "body", mutation.Body), nil
	case MutationReply:
		if mutation.Discussion.Kind != DiscussionCode {
			return writeAPIArgs(fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", request.Number), "body", mutation.Body), nil
		}
		replyID := mutation.Discussion.ReplyID
		if replyID == "" {
			replyID = mutation.Discussion.ID
		}
		commentID, err := strconv.ParseInt(replyID, 10, 64)
		if err != nil || commentID <= 0 {
			return nil, errors.New("GitHub review comment ID is invalid")
		}
		return writeAPIArgs(fmt.Sprintf("%s/comments/%d/replies", base, commentID), "body", mutation.Body), nil
	case MutationApprove:
		fields := [][2]string{{"event", "APPROVE"}}
		if mutation.HeadSHA != "" {
			fields = append(fields, [2]string{"commit_id", mutation.HeadSHA})
		}
		return writeAPIFields("POST", base+"/reviews", fields), nil
	case MutationLineComment:
		if mutation.Line.HeadSHA == "" {
			return nil, errors.New("GitHub line comment position is incomplete")
		}
		place := githubPosition(mutation.Line)
		args := writeAPIFields("POST", base+"/comments", [][2]string{
			{"body", mutation.Body}, {"commit_id", mutation.Line.HeadSHA}, {"path", mutation.Line.Path},
			{"side", place.Side},
		})
		// --field sends a number; GitHub refuses the line as a string.
		args = append(args, "--field", "line="+strconv.Itoa(place.Line))
		if place.StartLine > 0 {
			args = append(args, "--raw-field", "start_side="+place.StartSide, "--field", "start_line="+strconv.Itoa(place.StartLine))
		}
		return args, nil
	case MutationResolve:
		if mutation.Discussion.Kind != DiscussionCode || mutation.Discussion.ID == "" || !mutation.Discussion.Resolvable {
			return nil, errors.New("GitHub discussion is not resolvable")
		}
		operation := "resolveReviewThread"
		if !mutation.Resolved {
			operation = "unresolveReviewThread"
		}
		query := fmt.Sprintf("mutation($threadId:ID!){%s(input:{threadId:$threadId}){thread{id isResolved}}}", operation)
		return []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "threadId=" + mutation.Discussion.ID}, nil
	default:
		return nil, fmt.Errorf("unsupported mutation %q", mutation.Kind)
	}
}

// githubPlace is where a comment is, as GitHub names it.
type githubPlace struct {
	Side      string `json:"side"`
	Line      int    `json:"line"`
	StartSide string `json:"start_side,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
}

func githubPosition(line LineTarget) githubPlace {
	side := "RIGHT"
	if line.oldSide() {
		side = "LEFT"
	}
	first, last := line.span()
	place := githubPlace{Side: side, Line: last}
	if line.several() {
		// Both ends on one side: a reader of the comment could not count from
		// one to the other else.
		place.StartSide, place.StartLine = side, first
	}
	return place
}

func gitlabMutationArgs(request ChangeRequest, mutation Mutation) ([]string, error) {
	base := fmt.Sprintf("projects/:fullpath/merge_requests/%d", request.Number)
	switch mutation.Kind {
	case MutationDelete:
		return []string{"api", "--method", "DELETE", base + "/notes/" + mutation.Discussion.CommentID}, nil
	case MutationEdit:
		return writeAPIArgsMethod("PUT", base+"/notes/"+mutation.Discussion.CommentID, "body", mutation.Body), nil
	case MutationWithdraw:
		return []string{"api", "--method", "POST", base + "/unapprove"}, nil
	case MutationComment:
		return writeAPIArgs(base+"/notes", "body", mutation.Body), nil
	case MutationReply:
		if mutation.Discussion.ID == "" {
			return nil, errors.New("GitLab discussion ID is required")
		}
		return writeAPIArgs(base+"/discussions/"+url.PathEscape(mutation.Discussion.ID)+"/notes", "body", mutation.Body), nil
	case MutationResolve:
		if mutation.Discussion.ID == "" || !mutation.Discussion.Resolvable {
			return nil, errors.New("GitLab discussion is not resolvable")
		}
		return writeAPIArgsMethod("PUT", base+"/discussions/"+url.PathEscape(mutation.Discussion.ID), "resolved", strconv.FormatBool(mutation.Resolved)), nil
	case MutationApprove:
		if mutation.HeadSHA != "" {
			return writeAPIArgs(base+"/approve", "sha", mutation.HeadSHA), nil
		}
		return []string{"api", "--method", "POST", base + "/approve"}, nil
	case MutationLineComment:
		position, err := gitlabPosition(mutation.Line)
		if err != nil {
			return nil, err
		}
		// glab sends a JSON body, so the position goes as one object.
		args := writeAPIArgs(base+"/discussions", "body", mutation.Body)
		return append(args, "--field", "position="+position), nil
	default:
		return nil, fmt.Errorf("unsupported mutation %q", mutation.Kind)
	}
}

// gitlabPosition is the place of a comment as GitLab's JSON names it.
func gitlabPosition(line LineTarget) (string, error) {
	if line.Path == "" || line.BaseSHA == "" || line.StartSHA == "" || line.HeadSHA == "" || (line.OldLine <= 0 && line.NewLine <= 0) {
		return "", errors.New("GitLab line comment position is incomplete")
	}
	oldPath := line.PreviousPath
	if oldPath == "" {
		oldPath = line.Path
	}
	position := map[string]any{
		"position_type": "text",
		"base_sha":      line.BaseSHA, "start_sha": line.StartSHA, "head_sha": line.HeadSHA,
		"old_path": oldPath, "new_path": line.Path,
	}
	number := func(at map[string]any, old, next int) map[string]any {
		if old > 0 {
			at["old_line"] = old
		}
		if next > 0 {
			at["new_line"] = next
		}
		return at
	}
	number(position, line.OldLine, line.NewLine)
	if line.several() {
		// Its own pages find the lines by a code: the file, and how far each
		// side had come at that line.
		file := sha1.Sum([]byte(line.Path))
		end := func(old, next int) map[string]any {
			atOld, atNew := patchPlace(line.Patch, old, next)
			at := number(map[string]any{"line_code": fmt.Sprintf("%x_%d_%d", file, atOld, atNew)}, old, next)
			switch {
			case old <= 0:
				at["type"] = "new"
			case next <= 0:
				at["type"] = "old"
			}
			return at
		}
		position["line_range"] = map[string]any{"start": end(line.StartOldLine, line.StartNewLine), "end": end(line.OldLine, line.NewLine)}
	}
	encoded, err := json.Marshal(position)
	return string(encoded), err
}

// patchPlace is how far each side of a patch has come at a line of it: the
// line's own number, and on the side it is not on, the next one there.
func patchPlace(patch string, old, next int) (atOld, atNew int) {
	for at := range diffLines(patch) {
		if at.old == old && at.new == next {
			return at.nextOld, at.nextNew
		}
	}
	return max(old, 0), max(next, 0)
}

// toolProvider is the provider a hosting tool speaks to.
func toolProvider(tool string) Provider {
	return map[string]Provider{"gh": GitHub, "glab": GitLab, giteaTool: Gitea, gerritTool: Gerrit,
		bitbucketCloudTool: Bitbucket, bitbucketServerTool: Bitbucket}[tool]
}

// providerMatchesTool keeps an action on a request from one provider from
// being sent to another provider's API.
func providerMatchesTool(provider Provider, tool string) bool {
	of := toolProvider(tool)
	return of == "" || of == provider
}

func writeAPIArgs(endpoint, field, value string) []string {
	return writeAPIArgsMethod("POST", endpoint, field, value)
}

func writeAPIArgsMethod(method, endpoint, field, value string) []string {
	return []string{"api", "--method", method, endpoint, "--raw-field", field + "=" + value}
}

func writeAPIFields(method, endpoint string, fields [][2]string) []string {
	args := []string{"api", "--method", method, endpoint}
	for _, field := range fields {
		args = append(args, "--raw-field", field[0]+"="+field[1])
	}
	return args
}
