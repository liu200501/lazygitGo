package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Gitea and Forgejo take a file only onto a comment, issue or request that is
// already there. So the text is posted with stand-in addresses, the files are
// attached to it, and it is written again with their own.

// FilesError is a failure to attach files to what was just posted. Posted says
// it stayed, without all of them; otherwise it was taken back.
type FilesError struct {
	Posted bool
	Err    error
}

func (e *FilesError) Error() string {
	if e.Posted {
		return "It was posted without its files. " + e.Err.Error()
	}
	return "The file was not uploaded, so nothing was posted. " + e.Err.Error()
}

func (e *FilesError) Unwrap() error { return e.Err }

// PostedWithoutFiles says a change that failed is on the server all the same,
// without its files: posting it again would have it there twice.
func PostedWithoutFiles(err error) bool {
	var files *FilesError
	return errors.As(err, &files) && files.Posted
}

// File is a file of a comment.
type File struct {
	Name string
	Data []byte
}

type filesKey struct{}

// WithFiles gives what is posted under ctx its files, by the stand-in address
// the text names each with.
func WithFiles(ctx context.Context, files map[string]File) context.Context {
	return context.WithValue(ctx, filesKey{}, files)
}

func filesOf(ctx context.Context) map[string]File {
	files, _ := ctx.Value(filesKey{}).(map[string]File)
	return files
}

// namesFiles says body names one of the files posted under ctx.
func namesFiles(ctx context.Context, body string) bool {
	for address := range filesOf(ctx) {
		if strings.Contains(body, address) {
			return true
		}
	}
	return false
}

// attachingRunner is the transport that can attach a file to what an address
// names, and returns the attachment's id.
type attachingRunner interface {
	HostingAttach(ctx context.Context, endpoint, name string, data []byte) (string, error)
}

// attachGitea puts the files body names onto at, an issue, a request or a
// comment, and writes the body with their addresses.
func (c *cliClient) attachGitea(ctx context.Context, at, body string) error {
	files := filesOf(ctx)
	var named []string
	for address := range files {
		if strings.Contains(body, address) {
			named = append(named, address)
		}
	}
	if len(named) == 0 {
		return nil
	}
	runner, ok := c.runner.(attachingRunner)
	if !ok {
		return errors.New("files cannot be uploaded from this repository")
	}
	slices.Sort(named)
	for _, address := range named {
		id, err := runner.HostingAttach(ctx, "{repository}/"+at+"/assets", files[address].Name, files[address].Data)
		if err != nil {
			return err
		}
		body = playedVideo(body, address, files[address].Name)
		body = strings.ReplaceAll(body, address, "/attachments/"+id)
	}
	_, err := c.send(ctx, giteaTool, http.MethodPatch, "{repository}/"+at, [][2]string{{"body", body}})
	return err
}

// playedVideo has the server's page play a video whose link is alone in its
// line, as adding one on that page does.
func playedVideo(body, address, name string) string {
	if !slices.Contains([]string{".mp4", ".mov", ".webm"}, strings.ToLower(filepath.Ext(name))) {
		return body
	}
	link := regexp.MustCompile(`(?m)^\[(?:\\.|[^\]\\\n])*\]\(` + regexp.QuoteMeta(address) + `\)[ \t]*$`)
	return link.ReplaceAllLiteralString(body, `<video src="`+address+`" title="`+html.EscapeString(name)+`" controls></video>`)
}

// attachGiteaComment gives the comment a write answered with its files. One that
// cannot have them is taken back, so that nothing is posted by half.
func (c *cliClient) attachGiteaComment(ctx context.Context, request ChangeRequest, kind DiscussionKind, answer, body string) error {
	if len(filesOf(ctx)) == 0 {
		return nil
	}
	var posted struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer), &posted); err != nil || posted.ID <= 0 {
		return errors.New("the server did not say which comment it posted")
	}
	comment := Discussion{Kind: kind}
	if kind == DiscussionCode {
		// A comment on the diff is posted in a review of its own.
		comment.ReviewID = strconv.FormatInt(posted.ID, 10)
		var comments []giteaReviewComment
		endpoint := fmt.Sprintf("{repository}/pulls/%d/reviews/%d/comments", request.Number, posted.ID)
		if err := c.run(ctx, giteaTool, []string{"api", endpoint}, &comments); err != nil {
			return err
		}
		if len(comments) != 1 {
			return errors.New("the server did not say which comment it posted")
		}
		posted.ID = comments[0].ID
	}
	comment.CommentID = strconv.FormatInt(posted.ID, 10)
	err := c.attachGitea(ctx, "issues/comments/"+comment.CommentID, body)
	if err == nil {
		return nil
	}
	undo := c.deleteGiteaComment(context.WithoutCancel(ctx), request, comment)
	return &FilesError{Posted: undo != nil, Err: err}
}
