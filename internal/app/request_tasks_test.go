package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// pressTask clicks the box of the last task of the text that has said in it.
func (h *harness) pressTask(t *testing.T, said string) {
	t.Helper()
	for range 40 {
		h.refresh()
		written, ok := h.written(said)
		if !ok {
			t.Fatalf("no text with %q: %q", said, h.texts())
		}
		at := ui.Point{X: written.Bounds.X + 10, Y: written.Bounds.Y + written.Bounds.H - 9}
		if at.Y > 200 && at.Y < 730 {
			h.tester.ClickAt(at)
			h.refresh()
			return
		}
		h.tester.Scroll(ui.Point{X: 900, Y: 600}, 0, at.Y-520)
	}
	t.Fatalf("the tasks of %q are out of reach", said)
}

// talkedWork is a request with tasks in the reader's own comment, in one of
// someone else's, and in a comment on a line with a suggestion between them.
func talkedWork(t *testing.T) *hostedWork {
	return reviewedWork(t, "ann", func(w *hostedWork) {
		w.host.talk[0]["body"] = "Mine\n\n- [ ] one\n- [ ] two"
		theirs := map[string]any{"id": 13, "body": "Theirs\n\n- [ ] three", "user": map[string]any{"login": "bob"}, "created_at": "2026-12-24T11:30:00Z"}
		w.host.talk = append(w.host.talk, theirs)
		line := w.host.lines["7"][0]
		line["user"] = map[string]any{"login": "me"}
		line["body"] = "Above\n\n- [ ] four\n\n```suggestion\nthree\n```\n\nBelow\n\n- [ ] five\n- [ ] six"
	})
}

func (w *hostedWork) commentBody(id string) string {
	w.host.mu.Lock()
	defer w.host.mu.Unlock()
	text, _ := w.host.comment(id)["body"].(string)
	return text
}

func TestTasksInOwnCommentsAreTicked(t *testing.T) {
	w := talkedWork(t)
	cr := &w.app.changeRequests
	// What is being written elsewhere stays.
	cr.commentDraft = "Half a thought"
	w.pressTask(t, "Mine")
	w.until("the change", func() bool { return !cr.mutationBusy && strings.Contains(w.commentBody("11"), "[x]") })
	if got := w.commentBody("11"); got != "Mine\n\n- [ ] one\n- [x] two" {
		t.Errorf("the server has %q", got)
	}
	if cr.commentDraft != "Half a thought" {
		t.Errorf("the draft is %q", cr.commentDraft)
	}
	w.until("the page to have it", func() bool {
		return cr.detail != nil && strings.Contains(cr.detail.Discussions[0].Body, "- [x] two") && !cr.detailLoading
	})
	issueShot(t, w.harness, "comment-tasks")
	// And back again.
	w.pressTask(t, "Mine")
	w.until("the change back", func() bool { return !cr.mutationBusy && !strings.Contains(w.commentBody("11"), "[x]") })

	calls := len(w.host.changes("PATCH", ""))
	w.pressTask(t, "Theirs")
	if cr.mutationBusy || len(w.host.changes("PATCH", "")) != calls {
		t.Error("a task in someone else's comment was ticked")
	}
}

// The parts of a comment with a suggestion are counted as one text.
func TestTaskBelowASuggestionIsTheRightOne(t *testing.T) {
	w := talkedWork(t)
	cr := &w.app.changeRequests
	w.pressTask(t, "Below")
	issueShot(t, w.harness, "suggestion-tasks")
	w.until("the change", func() bool { return !cr.mutationBusy && strings.Contains(w.commentBody("12"), "[x]") })
	if got := w.commentBody("12"); !strings.Contains(got, "- [ ] four") || !strings.Contains(got, "- [ ] five") || !strings.Contains(got, "- [x] six") {
		t.Errorf("the server has %q", got)
	}
}

// A comment that was changed elsewhere is not written over, and an edit that is
// open meanwhile keeps its text.
func TestTickDoesNotOverwriteAChangedComment(t *testing.T) {
	w := talkedWork(t)
	cr := &w.app.changeRequests
	w.host.mu.Lock()
	w.host.talk[0]["body"] = "Mine, reworded\n\n- [ ] one"
	w.host.mu.Unlock()
	cr.openEdit("12", "Being rewritten")
	w.pressTask(t, "Mine")
	w.until("the refusal", func() bool { return !cr.mutationBusy && cr.mutationErr != "" })
	if got := w.commentBody("11"); got != "Mine, reworded\n\n- [ ] one" {
		t.Errorf("the server has %q", got)
	}
	if cr.mutationErr != string(forge.ErrTextChanged) {
		t.Errorf("said %q", cr.mutationErr)
	}
	if cr.editFor != "12" || cr.editDraft != "Being rewritten" {
		t.Errorf("the open edit is %q of %q", cr.editDraft, cr.editFor)
	}
	if body := cr.detail.Discussions[0].Body; strings.Contains(body, "[x]") {
		t.Errorf("the page still shows %q", body)
	}
}

func TestTasksOfAnIssueAreTicked(t *testing.T) {
	h, session := openIssuesHarness(t)
	a := h.app
	show := func(canEdit bool) {
		detail := *a.issues.detail
		detail.CanEdit = canEdit
		detail.Issue.Body = "Plan\n\n- [ ] first"
		detail.Comments = []forge.Discussion{
			{ID: "501", CommentID: "501", Author: "sam", Body: "Theirs\n\n- [ ] third"},
			{ID: "502", CommentID: "502", Author: "octo", Body: "Mine\n\n- [ ] second"},
		}
		session.mu.Lock()
		session.texts = map[string]string{"issues/12": detail.Issue.Body, "comments/502": detail.Comments[1].Body}
		session.writes = nil
		session.mu.Unlock()
		a.showIssueDetail(detail)
		h.refresh()
	}
	quiet := func(what, text string) {
		t.Helper()
		h.pressTask(t, text)
		if a.issues.busy != "" || len(session.written()) != 0 {
			t.Errorf("%s was ticked: %v", what, session.written())
		}
	}
	wrote := func(want ...string) {
		t.Helper()
		h.waitFor(t, "the change", func() bool { return a.issues.busy == "" && !a.issues.reading })
		got := session.written()
		if len(got) != 1 {
			t.Fatalf("wrote %q, error %q", got, a.issues.writeErr)
		}
		for _, part := range want {
			if !strings.Contains(got[0], part) {
				t.Errorf("%q is not in %q", part, got[0])
			}
		}
	}
	show(false)
	quiet("a description of someone else's", "Plan")
	quiet("a comment of someone else's", "Theirs")
	issueShot(t, h, "issue-tasks")
	h.pressTask(t, "Mine")
	wrote("PATCH", "issues/comments/502", "- [x] second")
	show(true)
	h.pressTask(t, "Plan")
	wrote("PATCH", "issues/12", "- [x] first")

	show(true)
	session.mu.Lock()
	session.texts["comments/502"] = "Someone was here"
	session.mu.Unlock()
	h.pressTask(t, "Mine")
	h.waitFor(t, "the refusal", func() bool { return a.issues.busy == "" })
	if a.issues.writeErr != string(forge.ErrTextChanged) || len(session.written()) != 0 {
		t.Errorf("said %q, wrote %v", a.issues.writeErr, session.written())
	}
	if body := a.issues.detail.Comments[1].Body; strings.Contains(body, "[x]") {
		t.Errorf("the page still shows %q", body)
	}
}
