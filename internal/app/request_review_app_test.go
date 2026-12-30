package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui/editor"
)

// reviewedWork shows a request of someone else's that was talked about: a
// comment of the reader's own, and a suggestion on a line.
func reviewedWork(t *testing.T, author string, more func(w *hostedWork)) *hostedWork {
	t.Helper()
	w := newHostedWork(t, func(w *hostedWork) {
		w.git("checkout", "-q", "-b", "feature/words")
		w.commit("readme.txt", "one\n2\n3\nfour\nfive\n", "Count in digits")
		w.git("push", "-q", "-u", "origin", "HEAD")
		pull := w.host.openPull("octo/app", "feature/words", "main", "Count in digits", "Digits are **shorter**.")
		pull["user"] = map[string]any{"login": author}
		said := func(id int, login, body string) map[string]any {
			return map[string]any{"id": id, "body": body, "user": map[string]any{"login": login}, "created_at": "2026-12-24T11:00:00Z", "updated_at": "2026-12-24T11:00:00Z"}
		}
		w.host.talk = []map[string]any{said(11, "me", "Why digits?")}
		review := said(7, "bob", "")
		review["state"], review["comments_count"], review["submitted_at"] = "COMMENT", 1, "2026-12-24T11:00:00Z"
		w.host.reviews = []map[string]any{review}
		line := said(12, "bob", "A word is better here:\n\n```suggestion\nthree\n```\n")
		line["path"], line["position"], line["pull_request_review_id"] = "readme.txt", 3, 7
		line["diff_hunk"] = "@@ -1,3 +1,5 @@\n one\n-two\n-three\n+2\n+3"
		w.host.lines = map[string][]map[string]any{"7": {line}}
		if more != nil {
			more(w)
		}
	})
	w.app.setWorkspaceTab(sectionPullRequests)
	w.until("the request", func() bool {
		cr := &w.app.changeRequests
		return cr.detail != nil && (cr.standing != nil || cr.standingErr != "" || cr.readOnly != "")
	})
	w.app.pendingToasts = nil
	return w
}

// comment opens the box at lines of the shown file's new side, as dragging over
// their numbers and pressing + does.
func (w *hostedWork) comment(first, last int, text string) {
	w.t.Helper()
	cr := &w.app.changeRequests
	w.until("the diff", func() bool { return cr.diffLines.state != nil && len(cr.diffLines.sides[editor.DiffNew]) > 0 })
	rows := editor.DiffLineRange{Side: editor.DiffNew, Start: -1}
	for i, at := range cr.diffLines.sides[editor.DiffNew] {
		if at.new == first {
			rows.Start = i
		}
		if at.new == last {
			rows.End = i
		}
	}
	if rows.Start < 0 {
		w.t.Fatalf("line %d is not in the diff", first)
	}
	cr.diffLines.state.SetSelectedLines(rows, true)
	cr.diffLines.state.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: rows.End, End: rows.End})
	w.until("the box", func() bool { return cr.lineTarget != nil })
	cr.lineDraft = text
	w.refresh()
	w.refresh()
}

func TestReviewIsWrittenAndSentTogether(t *testing.T) {
	w := reviewedWork(t, "ann", nil)
	cr := &w.app.changeRequests
	issueShot(t, w.harness, "review-overview")
	w.app.showRequestChanges("readme.txt")
	w.comment(2, 2, "Which numbers?")
	issueShot(t, w.harness, "review-line-box")
	w.click("Keep it until you finish the review")
	if len(cr.review.notes) != 1 || cr.lineTarget != nil || len(w.host.changes("POST", "/reviews")) != 0 {
		t.Fatalf("waiting %+v", cr.review.notes)
	}
	w.comment(5, 5, "And six?")
	issueShot(t, w.harness, "review-last-line")
	w.click("Keep it until you finish the review")
	issueShot(t, w.harness, "review-waiting")
	w.click("Finish review (2)")
	if !cr.reviewing || !w.says("2 comments on the diff") {
		t.Fatalf("the review did not open: %q", w.texts())
	}
	w.click("Request changes")
	if w.app.reviewProblem(forge.VerdictChanges) == "" || !w.says("Say what has to change") {
		t.Fatalf("changes can be asked for without a word: %q", w.texts())
	}
	w.click("Review text")
	w.tester.Type("Please spell them out")
	w.until("the text", func() bool { return strings.Contains(cr.review.body, "Please spell them out") })
	issueShot(t, w.harness, "review-dialog")
	w.click("Send review")
	w.until("the review", func() bool { return !cr.mutationBusy && !cr.reviewing })
	posted := w.host.changes("POST", "octo/app/pulls/1/reviews")
	if len(posted) != 1 || posted[0]["event"] != "REQUEST_CHANGES" || !strings.Contains(posted[0]["body"].(string), "Please spell them out") {
		t.Fatalf("posted %v", posted)
	}
	if comments := posted[0]["comments"].([]any); len(comments) != 2 {
		t.Fatalf("sent %v", comments)
	}
	if !cr.review.empty() {
		t.Errorf("kept %+v", cr.review)
	}
}

func TestReviewTheServerRefusesStays(t *testing.T) {
	w := reviewedWork(t, "ann", func(w *hostedWork) {
		w.host.refuse = func(method, path string) (int, string) {
			if method == "POST" && strings.HasSuffix(path, "/reviews") {
				return 422, "reviews are closed"
			}
			return 0, ""
		}
	})
	cr := &w.app.changeRequests
	w.app.showRequestChanges("readme.txt")
	w.comment(2, 2, "Which numbers?")
	w.click("Keep it until you finish the review")
	w.app.openReview(forge.VerdictComment)
	w.click("Send review")
	w.until("the refusal", func() bool { return !cr.mutationBusy && cr.mutationErr != "" })
	if !cr.reviewing || len(cr.review.notes) != 1 || !w.says("reviews are closed") {
		t.Fatalf("open %v, kept %+v, says %q", cr.reviewing, cr.review.notes, w.texts())
	}
	issueShot(t, w.harness, "review-refused")
	w.click("Discard review")
	issueShot(t, w.harness, "review-discard")
	if !cr.reviewing || w.app.confirm == nil {
		t.Fatal("the question is not above the review")
	}
	w.click("Discard")
	if !cr.review.empty() {
		t.Fatalf("kept %+v", cr.review)
	}
}

func TestSuggestionIsShownAppliedAndWritten(t *testing.T) {
	w := reviewedWork(t, "me", nil)
	cr := &w.app.changeRequests
	if !w.says("Suggested change") || w.says("```suggestion") {
		t.Fatalf("no card: %q", w.texts())
	}
	w.app.setWorkspaceTab(sectionPullRequests)
	w.app.showRequestChanges("readme.txt")
	w.until("the diff", func() bool { return cr.diffLines.state != nil })
	w.refresh()
	issueShot(t, w.harness, "suggestion-in-diff")
	w.click("Apply suggestion")
	issueShot(t, w.harness, "suggestion-apply")
	w.click("Apply")
	w.until("the commit", func() bool { return !cr.mutationBusy && len(w.host.changes("PUT", "contents/readme.txt")) == 1 })
	if sent := w.host.changes("PUT", "contents/readme.txt")[0]; sent["branch"] != "feature/words" {
		t.Errorf("committed %v", sent)
	}
	w.comment(2, 3, "")
	issueShot(t, w.harness, "suggestion-box")
	w.click("Suggest a change")
	// Gitea takes a comment on one line: the last.
	if want := "```suggestion\n3\n```"; !strings.Contains(cr.lineDraft, want) {
		t.Errorf("wrote %q", cr.lineDraft)
	}
	issueShot(t, w.harness, "suggestion-write")
}

func TestRequestAndCommentAreEdited(t *testing.T) {
	w := reviewedWork(t, "me", nil)
	cr := &w.app.changeRequests
	w.click("Edit comment")
	issueShot(t, w.harness, "comment-edit")
	cr.editDraft = "Why digits, really?"
	w.reveal("Save")
	w.click("Save")
	w.until("the comment", func() bool { return !cr.mutationBusy && cr.editFor == "" })
	if sent := w.host.changes("PATCH", "issues/comments/11"); len(sent) != 1 || sent[0]["body"] != "Why digits, really?" {
		t.Fatalf("sent %v", sent)
	}
	w.click("Edit request")
	if !cr.editor.open || cr.editor.changed() {
		t.Fatalf("the editor begins with %+v", cr.editor)
	}
	cr.editor.edit.Title = "Digits"
	issueShot(t, w.harness, "request-edit")
	// Someone else changes it meanwhile.
	w.host.mu.Lock()
	w.host.pulls[0]["body"] = "Digits are longer."
	w.host.mu.Unlock()
	cr.editor.edit.Body = "Digits it is."
	w.click("Save")
	w.until("the warning", func() bool { return !cr.mutationBusy && cr.editor.theirs })
	issueShot(t, w.harness, "request-edit-meanwhile")
	if !cr.editor.open || cr.editor.edit.Body != "Digits it is." || !w.says("The text was changed on the server while you wrote.") {
		t.Fatalf("%+v, says %q", cr.editor, w.texts())
	}
	w.until("the request again", func() bool { return cr.detail.Description == "Digits are longer." })
	w.click("Save")
	w.until("the change", func() bool { return !cr.editor.open && !cr.mutationBusy })
	if sent := w.host.changes("PATCH", "pulls/1"); len(sent) != 1 || sent[0]["title"] != "Digits" || sent[0]["body"] != "Digits it is." {
		t.Fatalf("sent %v", sent)
	}
}

func TestReviewersAreChosen(t *testing.T) {
	w := reviewedWork(t, "me", nil)
	cr := &w.app.changeRequests
	w.app.chooseReviewers()
	w.until("the people", func() bool { return w.says("Ann Lee") })
	issueShot(t, w.harness, "reviewers")
	w.click("Ann Lee")
	w.click("Save")
	w.until("the reviewers", func() bool { return !cr.mutationBusy && len(w.host.changes("POST", "requested_reviewers")) == 1 })
	if sent := w.host.changes("POST", "requested_reviewers")[0]["reviewers"].([]any); len(sent) != 1 || sent[0] != "ann" {
		t.Fatalf("asked %v", sent)
	}
}

func TestOwnVerdictIsTakenBack(t *testing.T) {
	w := reviewedWork(t, "ann", func(w *hostedWork) {
		w.host.reviews = append(w.host.reviews, map[string]any{"id": 8, "state": "APPROVED", "body": "", "user": map[string]any{"login": "me"}, "submitted_at": "2026-12-24T12:00:00Z"})
	})
	cr := &w.app.changeRequests
	if !w.says("You approved this.") {
		t.Fatalf("says %q", w.texts())
	}
	issueShot(t, w.harness, "verdict-own")
	w.click("Take back")
	w.app.confirm.run()
	w.app.confirm = nil
	w.until("it", func() bool { return !cr.mutationBusy && len(w.host.changes("DELETE", "pulls/1/reviews/8")) == 1 })
}

func TestReadOnlyTokenSaysSo(t *testing.T) {
	w := reviewedWork(t, "ann", func(w *hostedWork) { w.host.readOnly = true })
	issueShot(t, w.harness, "request-read-only")
	if w.app.changeRequests.readOnlyReason() == "" || w.tester.HasText("Add comment") || w.tester.HasText("Edit request") {
		t.Fatalf("reason %q, says %q", w.app.changeRequests.readOnlyReason(), w.texts())
	}
	w.app.showRequestChanges("readme.txt")
	w.until("the diff", func() bool { return w.app.changeRequests.diffLines.state != nil })
	if w.app.changeRequests.diffLines.state.OnGutterButton != nil {
		t.Error("lines can be commented on")
	}
}

func TestBranchIsUpdatedOnTheServer(t *testing.T) {
	w := reviewedWork(t, "me", func(w *hostedWork) {
		w.git("checkout", "-q", "main")
		w.commit("other.txt", "later\n", "Go on")
		w.git("push", "-q", "origin", "main")
		w.git("checkout", "-q", "feature/words")
		w.host.pulls[0]["base"].(map[string]any)["sha"] = w.host.tip("octo/app", "main")
		w.host.projects["octo/app"]["allow_rebase_update"] = true
	})
	a, cr := w.app, &w.app.changeRequests
	if offer, ok := a.requestOffer(forge.ActionUpdateBranch); !ok || offer.Blocked != "" {
		t.Fatalf("offered %v, %+v, says %q", ok, offer, w.texts())
	}
	item, _ := a.selectedChangeRequest()
	local := w.git("rev-parse", "HEAD")
	a.confirmUpdateOnServer(item)
	w.refresh()
	issueShot(t, w.harness, "request-update-branch")
	if !w.says("Merge the target into the branch, which adds one commit to it") {
		t.Errorf("does not say how: %q", w.texts())
	}
	w.click("Update")
	w.until("the update", func() bool { return !cr.mutationBusy && len(w.host.changes("POST", "pulls/1/update")) == 1 })
	if now := w.git("rev-parse", "HEAD"); now != local || w.git("status", "--porcelain") != "" {
		t.Error("the update touched the files here")
	}
}
