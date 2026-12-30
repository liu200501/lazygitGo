package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// uploadingSession is an issueSession that takes files.
type uploadingSession struct {
	*issueSession
	kinds   repository.UploadKinds
	refuse  func(name string, size int64) error
	uploads []string
	fail    error
}

func (s *uploadingSession) HostingUploads(context.Context) repository.UploadKinds { return s.kinds }

func (s *uploadingSession) HostingAccepts(_ context.Context, name string, size int64) error {
	if s.refuse != nil {
		return s.refuse(name, size)
	}
	return nil
}

func (s *uploadingSession) HostingAttaches(context.Context) bool { return false }

func (s *uploadingSession) HostingUpload(_ context.Context, name string, data []byte) (repository.HostedFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return repository.HostedFile{}, s.fail
	}
	s.uploads = append(s.uploads, name)
	stored := repository.HostedFile{Address: "https://github.com/user-attachments/assets/abc"}
	if strings.HasSuffix(name, ".mp4") {
		stored.Playing = stored.Address
	}
	return stored, nil
}

func TestCommentEditorPastesAndUploadsPictures(t *testing.T) {
	h, issues := openIssuesHarness(t)
	session := &uploadingSession{issueSession: issues, kinds: repository.UploadsFiles}
	h.app.session = session
	h.app.issues.comment = "See **this** screenshot:"
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-editor")
	if err := h.tester.Click("Add comment"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.issues.comment != "See **this** screenshot:" {
		t.Fatalf("showing and clicking the editor changed the draft: %q", h.app.issues.comment)
	}
	h.tester.Key(ui.Cmd, ui.KeyEnd)
	h.tester.Type(" done c g ? 1")
	h.refresh()
	if !strings.Contains(h.app.issues.comment, "done c g ? 1") {
		t.Fatalf("typing did not reach the draft: %q", h.app.issues.comment)
	}
	picture, err := os.ReadFile("testdata/paste.png")
	if err != nil {
		t.Fatal(err)
	}
	h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture))))
	h.tester.Key(ui.Cmd, ui.KeyEnd)
	h.tester.Key(ui.Cmd, ui.KeyV)
	// The editor reads the picture off the UI thread and posts it to the window.
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(h.app.issues.comment, draftFilePrefix); h.tester.Frame() {
		if time.Now().After(deadline) {
			t.Fatalf("the pasted picture never reached the draft: %q", h.app.issues.comment)
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-pasted")
	if len(session.uploads) != 0 {
		t.Fatal("uploaded before posting")
	}

	// A failed upload posts nothing and keeps the draft.
	session.fail = context.DeadlineExceeded
	draft := h.app.issues.comment
	h.app.postIssueComment()
	h.waitFor(t, "the failure", func() bool { return h.app.issues.busy == "" })
	if len(session.written()) != 0 || h.app.issues.comment != draft || h.app.issues.writeErr == "" {
		t.Fatalf("after a failed upload: wrote %v, draft %q, error %q", session.written(), h.app.issues.comment, h.app.issues.writeErr)
	}

	session.fail = nil
	h.app.postIssueComment()
	h.waitFor(t, "the comment", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
	got := session.written()
	if len(session.uploads) != 1 || len(got) != 1 || !strings.Contains(got[0], "user-attachments/assets/abc") || strings.Contains(got[0], draftFilePrefix) {
		t.Fatalf("uploads %v, wrote %q", session.uploads, got)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-cleared")

	// The Markdown tab edits the same draft.
	h.app.issues.comment = "# Title\n\n- one"
	if err := h.tester.Click("Markdown"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-source")
	if h.app.issues.comment != "# Title\n\n- one" {
		t.Fatalf("the source tab changed the draft: %q", h.app.issues.comment)
	}
}

func TestBareLinksStayBare(t *testing.T) {
	const page = "https://github.com/o/r/pull/3"
	self := "[" + page + "](" + page + ")"
	for in, want := range map[string]string{
		self:                    page,
		"see " + self + " now":  "see " + page + " now",
		"see " + self + ", now": "see " + self + ", now",
		"[text](" + page + ")":  "[text](" + page + ")",
		"`" + self + "`":        "`" + self + "`",
		self + "\n" + self:      page + "\n" + page,
		"!" + self:              "!" + self,
	} {
		if got := bareLinks(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

// The Markdown tab takes a picture as the block editor does.
func TestMarkdownTabTakesAPicture(t *testing.T) {
	h, issues := openIssuesHarness(t)
	h.app.session = &uploadingSession{issueSession: issues, kinds: repository.UploadsFiles}
	h.app.writingSource = true
	h.app.issues.comment = "before after"
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	if err := h.tester.Click("Add comment"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Key(0, ui.KeyLeft)
	picture, err := os.ReadFile("testdata/paste.png")
	if err != nil {
		t.Fatal(err)
	}
	h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture))))
	h.tester.Key(ui.Cmd, ui.KeyV)
	h.waitFor(t, "the picture", func() bool { return strings.HasPrefix(h.app.issues.comment, "![image]("+draftFilePrefix) })
	if !strings.HasSuffix(h.app.issues.comment, ")before after") {
		t.Fatalf("draft = %q", h.app.issues.comment)
	}
	// Text still pastes as text, and undo takes the picture out again.
	h.tester.SetClipboard("words")
	h.tester.Key(ui.Cmd, ui.KeyV)
	h.refresh()
	if !strings.Contains(h.app.issues.comment, ")wordsbefore") {
		t.Fatalf("draft = %q", h.app.issues.comment)
	}
}
