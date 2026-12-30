package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Every box a request is written in takes files, dropped and pasted, and they
// go up with what is posted.
func openCommentBox(w *hostedWork) {
	w.tester.Scroll(ui.Point{X: 950, Y: 500}, 0, 4000)
	// What is beside the text on a wide page is under it here.
	w.tester.Scroll(ui.Point{X: 950, Y: 500}, 0, -220)
	w.refresh()
	w.click("Add comment")
}

// reveal scrolls the shown request until the middle of what is labeled so is in
// view. How far down it is depends on the system's fonts.
func (w *hostedWork) reveal(label string) {
	w.t.Helper()
	w.refresh()
	for range 40 {
		box, ok := w.tester.Find(label)
		if !ok {
			w.t.Fatalf("nothing labeled %q: %q", label, w.texts())
		}
		if box.Center().Y < 700 {
			return
		}
		w.tester.Scroll(ui.Point{X: 950, Y: 360}, 0, 60)
		w.refresh()
	}
	w.t.Fatalf("%q does not scroll into view", label)
}

func TestRequestCommentTakesFiles(t *testing.T)     { testBoxTakesFiles(t, "comment") }
func TestRequestReplyTakesFiles(t *testing.T)       { testBoxTakesFiles(t, "reply") }
func TestRequestLineCommentTakesFiles(t *testing.T) { testBoxTakesFiles(t, "line") }
func TestRequestDescriptionTakesFiles(t *testing.T) { testBoxTakesFiles(t, "description") }
func TestNewRequestTakesFiles(t *testing.T)         { testBoxTakesFiles(t, "new request") }

func testBoxTakesFiles(t *testing.T, name string) {
	picture, note, _ := draftFixtures(t)
	type box struct {
		label string
		open  func(w *hostedWork)
		draft func(w *hostedWork) string
		send  func(w *hostedWork)
		done  func(w *hostedWork) bool
		// final is where the text goes once its files are up.
		final string
	}
	idle := func(w *hostedWork) bool {
		cr := &w.app.changeRequests
		return !cr.mutationBusy && cr.mutationErr == ""
	}
	b, ok := map[string]box{
		"comment": {label: "Add comment", open: openCommentBox,
			draft: func(w *hostedWork) string { return w.app.changeRequests.commentDraft }, send: func(w *hostedWork) {
				w.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: w.app.changeRequests.commentDraft})
			}, done: idle,
			final: "issues/comments/91"},
		"line": {label: "Comment on line", open: func(w *hostedWork) { w.app.showRequestChanges("readme.txt"); w.comment(2, 2, "") },
			draft: func(w *hostedWork) string { return w.app.changeRequests.lineDraft }, send: func(w *hostedWork) { w.click("Post line comment") }, done: idle,
			final: "issues/comments/92"},
		"reply": {label: "Reply to discussion", open: func(w *hostedWork) { w.app.changeRequests.openReply("11"); w.reveal("Reply to discussion") },
			draft: func(w *hostedWork) string { return w.app.changeRequests.replyDraft }, send: func(w *hostedWork) {
				w.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationReply, Body: w.app.changeRequests.replyDraft, Discussion: w.app.changeRequests.detail.Discussions[0]})
			}, done: idle, final: "issues/comments/91"},
		"new request": {label: "Description", open: func(w *hostedWork) { w.form(); w.click("Description") },
			draft: func(w *hostedWork) string { return w.app.newRequest.text.body }, send: func(w *hostedWork) { w.click("Push and create") },
			done:  func(w *hostedWork) bool { return !w.app.newRequest.open },
			final: "octo/app/issues/1"},
		"description": {label: "Description", open: func(w *hostedWork) { w.click("Edit request"); w.click("Description") },
			draft: func(w *hostedWork) string { return w.app.changeRequests.editor.edit.Body }, send: func(w *hostedWork) { w.click("Save") }, done: idle,
			final: "octo/app/issues/1"},
	}[name]
	if !ok {
		t.Fatalf("no box %q", name)
	}
	{
		for _, way := range []string{"drop", "paste"} {
			t.Run(way, func(t *testing.T) {
				var w *hostedWork
				if name == "new request" {
					w = newHostedWork(t, feature)
				} else {
					w = reviewedWork(t, "me", nil)
				}
				b.open(w)
				w.refresh()
				if way == "drop" {
					if !w.tester.DropFiles(draftBoxAt(t, w.harness, b.label), picture, note) {
						t.Fatal("the box did not take the drop")
					}
				} else {
					copied, err := transfer.FileData(picture, note)
					if err != nil {
						t.Fatal(err)
					}
					w.tester.SetClipboardData(copied)
					w.tester.Key(ui.Cmd, ui.KeyV)
				}
				w.pollFor(t, "the files", func() bool { return len(standIn.FindAllString(b.draft(w), -1)) == 2 })
				if w.host.assets != 0 {
					t.Fatal("the files went up before the text")
				}
				issueShot(t, w.harness, "request-files-"+strings.ReplaceAll(name, " ", "-")+"-"+way)
				b.send(w)
				w.until("the text on the server", func() bool { return b.done(w) && w.host.assets == 2 })
				final := w.host.changes("PATCH", b.final)
				if len(final) == 0 {
					final = w.host.changes("PATCH", "")
					t.Fatalf("nothing at %s: %v", b.final, final)
				}
				body, _ := final[len(final)-1]["body"].(string)
				if strings.Contains(body, draftFilePrefix) || !strings.Contains(body, "![截图 1](/attachments/file-") || strings.Count(body, "/attachments/file-") != 2 {
					t.Errorf("the text became %q", body)
				}
			})
		}
	}
}

// A file the server refuses takes back what was posted, and the draft stays.
func TestRequestCommentWithARefusedFileStays(t *testing.T) {
	picture, _, _ := draftFixtures(t)
	w := reviewedWork(t, "me", func(w *hostedWork) {
		w.host.refuse = func(method, path string) (int, string) {
			if strings.HasSuffix(path, "/assets") {
				return 500, "the disk is full"
			}
			return 0, ""
		}
	})
	cr := &w.app.changeRequests
	openCommentBox(w)
	if !w.tester.DropFiles(draftBoxAt(t, w.harness, "Add comment"), picture) {
		t.Fatal("the box did not take the drop")
	}
	w.pollFor(t, "the file", func() bool { return standIn.MatchString(cr.commentDraft) })
	draft := cr.commentDraft
	w.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: draft})
	w.until("the refusal", func() bool { return !cr.mutationBusy && cr.mutationErr != "" })
	if len(w.host.changes("DELETE", "issues/comments/91")) != 1 {
		t.Error("the comment stayed without its file")
	}
	if cr.commentDraft != draft || !w.says("the disk is full") {
		t.Errorf("kept %q, says %q", cr.commentDraft, cr.mutationErr)
	}
}

// A file dropped beside the text, on the toolbar, is for the draft and not for
// the window, which would open it.
func TestFilesDroppedOnTheToolbarGoIntoTheDraft(t *testing.T) {
	_, note, _ := draftFixtures(t)
	for _, source := range []bool{false, true} {
		h, _ := draftFilesHarness(t, source, repository.UploadsFiles)
		if !h.tester.DropFiles(draftBoxAt(t, h, "Rich text"), note) {
			t.Fatalf("source %v: the box did not take the drop", source)
		}
		h.pollFor(t, "the file", func() bool { return standIn.MatchString(h.app.issues.comment) })
	}
}

func TestRequestsOfTheOtherProjectAreShown(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.fork()
	})
	w.app.setWorkspaceTab(sectionPullRequests)
	w.until("the requests", func() bool { return w.app.changeRequests.loaded })
	projects := w.app.hostedProjects()
	if len(projects) != 2 {
		t.Fatalf("projects = %+v", projects)
	}
	other := projects[0]
	if w.app.showsHostedProject(other) {
		other = projects[1]
	}
	w.app.chooseHostedProject(other)
	w.until("the other project", func() bool { return w.app.changeRequests.loaded && w.app.showsHostedProject(other) })
	if !w.says(other.path) {
		t.Errorf("the page does not name %s: %q", other.path, w.texts())
	}
}
