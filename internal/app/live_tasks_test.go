package app

import (
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestLiveTasks ticks tasks on the servers internal/forge/live_test.go
// describes: in a request's description, a comment on it, a comment on a line
// and the answer to it, and in an issue and a comment on that.
func TestLiveTasks(t *testing.T) { eachLivePages(t, liveTasks) }

func liveTasks(t *testing.T, provider repository.PullRequestProvider, repo string, env []string) {
	l := openLivePages(t, provider, repo, env)
	a, cr := l.app, &l.app.changeRequests
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	text := func(name string) string { return name + " text\n\n- [ ] one\n- [ ] two" }
	const suggested = "```suggestion\nTWO\n```\n\n"

	options, err := l.client.CreateOptions(l.ctx)
	must("read the project", err)
	request, err := l.client.Create(l.ctx, forge.NewRequest{Source: l.branch, Target: options.DefaultTarget, Title: "Tasks " + l.stamp, Body: text("Description")})
	must("open the request", err)
	defer func() { _ = l.client.Perform(l.ctx, request, forge.Action{Kind: forge.ActionClose}) }()

	// read finds a comment on the server by how it begins.
	read := func(begin string) (forge.Discussion, string, forge.Detail) {
		t.Helper()
		for range 20 {
			detail, err := l.client.Get(l.ctx, request)
			must("read the request", err)
			for _, d := range detail.Discussions {
				if strings.HasPrefix(d.Body, begin) {
					return d, d.Body, detail
				}
				for _, reply := range d.Replies {
					if strings.HasPrefix(reply.Body, begin) {
						return d, reply.Body, detail
					}
				}
			}
			time.Sleep(time.Second)
		}
		t.Fatalf("the server has no %q", begin)
		return forge.Discussion{}, "", forge.Detail{}
	}
	must("comment", l.client.Mutate(l.ctx, request, forge.Mutation{Kind: forge.MutationComment, Body: text("Comment")}))
	_, _, detail := read("Comment text")
	for range 20 {
		if len(detail.Files) > 0 && detail.HeadSHA != "" {
			break
		}
		time.Sleep(time.Second)
		detail, err = l.client.Get(l.ctx, request)
		must("read the request", err)
	}
	if len(detail.Files) == 0 {
		t.Fatal("the server has no diff")
	}
	file := detail.Files[0]
	must("comment on a line", l.client.Mutate(l.ctx, request, forge.Mutation{Kind: forge.MutationLineComment,
		Body: "Line text\n\n- [ ] zero\n\n" + suggested + text("Lower"),
		Line: forge.LineTarget{Path: file.Path, NewLine: 2, Patch: file.Patch, BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA}}))
	thread, _, detail := read("Line text")
	must("answer", l.client.Mutate(l.ctx, request, forge.Mutation{Kind: forge.MutationReply, Body: text("Answer"), Discussion: thread, HeadSHA: detail.HeadSHA}))
	read("Answer text")

	a.setWorkspaceTab(sectionPullRequests)
	settled := func() bool {
		if cr.mutationErr != "" {
			t.Fatalf("refused: %s", cr.mutationErr)
		}
		return !cr.mutationBusy && !cr.detailLoading && !cr.detailRereading
	}
	l.wait("the request", func() bool {
		item, ok := a.selectedChangeRequest()
		return ok && item.Number == request.Number && cr.detail != nil && cr.standing != nil && settled()
	})
	ticked := func(where, now string) {
		t.Helper()
		if !strings.Contains(now, "- [ ] one") || !strings.Contains(now, "- [x] two") || strings.Contains(now, "[x] zero") {
			t.Errorf("%s: the server has %q", where, now)
		} else {
			t.Logf("%s: ticked on the server", where)
		}
	}
	l.pressTask(t, "Description text")
	l.wait("the description", settled)
	l.wait("the description on the server", func() bool {
		now, err := l.client.Get(l.ctx, request)
		must("read the request", err)
		_, body := forge.RequestText(request, now)
		return strings.Contains(body, "[x]")
	})
	now, err := l.client.Get(l.ctx, request)
	must("read the request", err)
	_, body := forge.RequestText(request, now)
	ticked("description", body)
	l.shot("tasks-request")
	for _, part := range []struct{ where, begin, press string }{
		{"comment", "Comment text", "Comment text"},
		{"comment on a line, below a suggestion", "Line text", "Lower text"},
		{"answer", "Answer text", "Answer text"},
	} {
		l.pressTask(t, part.press)
		l.wait("the "+part.where, settled)
		_, body, _ := read(part.begin)
		ticked(part.where, body)
	}
	l.shot("tasks-comments")

	// The page is behind: someone else has written meanwhile.
	thread, body, _ = read("Comment text")
	must("change it elsewhere", l.client.Mutate(l.ctx, request, forge.Mutation{Kind: forge.MutationEdit, Body: body + "\n\nMore", Discussion: thread}))
	l.pressTask(t, "Comment text")
	l.wait("the refusal", func() bool { return !cr.mutationBusy && cr.mutationErr != "" })
	if _, kept, _ := read("Comment text"); cr.mutationErr != string(forge.ErrTextChanged) || !strings.Contains(kept, "More") || !strings.Contains(kept, "[x] two") {
		t.Errorf("said %q, the server has %q", cr.mutationErr, kept)
	} else {
		t.Log("a comment changed elsewhere: refused, nothing lost")
	}

	if !forge.HasIssues(request.Provider) {
		return
	}
	issues := forge.NewIssueClient(l.session.(forge.CommandRunner))
	issue, err := issues.CreateIssue(l.ctx, "Tasks "+l.stamp, text("Issue"))
	must("open the issue", err)
	defer func() { _ = issues.SetIssueOpen(l.ctx, issue, false) }()
	must("comment on the issue", issues.CommentIssue(l.ctx, issue, text("Remark")))
	a.setWorkspaceTab(sectionIssues)
	st := &a.issues
	idle := func() bool {
		if st.writeErr != "" {
			t.Fatalf("refused: %s", st.writeErr)
		}
		return st.busy == "" && !st.reading
	}
	l.wait("the issue", func() bool {
		if !st.loading && !st.reading && (st.detail == nil || st.detail.Issue.Number != issue.Number || len(st.detail.Comments) == 0) {
			a.refreshIssues()
			time.Sleep(500 * time.Millisecond)
			return false
		}
		return st.detail != nil && idle()
	})
	for _, begin := range []string{"Issue text", "Remark text"} {
		l.pressTask(t, begin)
		l.wait(begin, idle)
	}
	written, err := issues.GetIssue(l.ctx, issue)
	must("read the issue", err)
	ticked("issue", written.Issue.Body)
	for _, comment := range written.Comments {
		if strings.HasPrefix(comment.Body, "Remark") {
			ticked("comment on the issue", comment.Body)
		}
	}
	l.shot("tasks-issue")
}
