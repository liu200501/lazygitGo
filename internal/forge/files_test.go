package forge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// fakeAttacher is a Gitea server that takes files, or refuses them.
type fakeAttacher struct {
	*bitbucketRunner
	attached []string
	fail     error
}

func (r *fakeAttacher) HostingAttach(_ context.Context, endpoint, name string, _ []byte) (string, error) {
	if r.fail != nil {
		return "", r.fail
	}
	r.attached = append(r.attached, endpoint+" "+name)
	return "uuid-" + name, nil
}

func (r *fakeAttacher) made(method, endpoint string) string {
	at := slices.IndexFunc(r.calls, func(c bitbucketCall) bool { return c.method == method && c.endpoint == endpoint })
	if at < 0 {
		return ""
	}
	return method + r.calls[at].body
}

func TestGiteaCommentGetsItsPictures(t *testing.T) {
	const comments, comment = "{repository}/issues/1/comments", "{repository}/issues/comments/7"
	open := func() (*fakeAttacher, context.Context) {
		runner := &fakeAttacher{bitbucketRunner: giteaRunner(map[string]string{"POST " + comments: `{"id":7}`, "PATCH " + comment: `{}`, "DELETE " + comment: ``})}
		return runner, WithFiles(context.Background(), map[string]File{"up/a.png": {"a.png", []byte("a")}, "up/unused.png": {"unused.png", []byte("b")}})
	}
	post := Mutation{Kind: MutationComment, Body: "see ![x](up/a.png) and ![x](up/a.png)"}
	request := ChangeRequest{Provider: Gitea, Number: 1}

	runner, ctx := open()
	if err := NewCLIClient(runner).Mutate(ctx, request, post); err != nil {
		t.Fatal(err)
	}
	if want := []string{comment + "/assets a.png"}; !slices.Equal(runner.attached, want) {
		t.Errorf("attached %q, want %q", runner.attached, want)
	}
	if body := runner.made("PATCH", comment); strings.Count(body, "/attachments/uuid-a.png") != 2 || strings.Contains(body, "up/a.png") {
		t.Errorf("the comment was written again as %q", body)
	}

	// Refused, the comment is taken back.
	runner, ctx = open()
	runner.fail = errors.New("file type is not allowed")
	err := NewCLIClient(runner).Mutate(ctx, request, post)
	if err == nil || !strings.Contains(err.Error(), "nothing was posted") || runner.made("DELETE", comment) == "" {
		t.Errorf("err = %v, calls %+v", err, runner.calls)
	}
}

func TestGiteaOutdatedFollowsTheText(t *testing.T) {
	const hunk = "@@ -1,2 +1,3 @@\n one\n+two"
	comment := giteaReviewComment{Path: "a", Position: 1, Hunk: hunk}
	if line, old, text, ok := comment.target(); line != 2 || old || text != "two" || !ok {
		t.Errorf("target = %d %v %q %v; the piece of diff counts, not the position", line, old, text, ok)
	}
	for patch, want := range map[string]bool{
		"@@ -1,2 +1,3 @@\n one\n+two\n three\n":         false,
		"@@ -1,2 +1,3 @@\n one\n+two\r\n three\n":       false,
		"@@ -1,2 +1,3 @@\n one\n+TWO\n three\n":         true,
		"@@ -8,2 +9,3 @@\n eight\n+nine\n":              true,
		"":                                              false,
		"diff --git a/a b/a\n--- a/a\n+++ b/a\n" + hunk: false,
	} {
		if got := giteaOutdated(comment, map[string]string{"a": patch}); got != want {
			t.Errorf("%q: outdated = %v", patch, got)
		}
	}
	removed := giteaReviewComment{Path: "a", OriginalPosition: 2, Hunk: "@@ -1,2 +1 @@\n one\n-two\n\\ No newline at end of file"}
	if line, old, text, ok := removed.target(); line != 2 || !old || text != "two" || !ok {
		t.Errorf("removed target = %d %v %q %v", line, old, text, ok)
	}
}
