package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// draftFilesHarness is an open issue whose comment box, in one of its two tabs,
// is on screen with the caret in it.
func draftFilesHarness(t *testing.T, source bool, kinds repository.UploadKinds) (*harness, *uploadingSession) {
	t.Helper()
	h, issues := openIssuesHarness(t)
	session := &uploadingSession{issueSession: issues, kinds: kinds}
	h.app.session = session
	h.app.writingSource = source
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	if err := h.tester.Click("Add comment"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	return h, session
}

// pollFor waits for what the editor puts in the draft: it hands files to the
// window itself, past the updates waitFor waits for.
func (h *harness) pollFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %s; the page says %q", what, h.texts())
		}
		h.updates.flushPending()
		h.tester.Frame()
	}
	h.refresh()
}

// draftBoxAt is a point inside the comment box.
func draftBoxAt(t *testing.T, h *harness, label string) ui.Point {
	t.Helper()
	box, ok := h.tester.Find(label)
	if !ok {
		t.Fatalf("no box %q: %q", label, h.texts())
	}
	return ui.Point{X: box.X + box.W/2, Y: box.Y + min(box.H/2, 40)}
}

// draftFixtures are a picture, a text file and a video on disk.
func draftFixtures(t *testing.T) (picture, note, video string) {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile("testdata/paste.png")
	if err != nil {
		t.Fatal(err)
	}
	picture, note, video = filepath.Join(dir, "截图 1.png"), filepath.Join(dir, "日志 [a].log"), filepath.Join(dir, "clip.mp4")
	for path, data := range map[string][]byte{picture: data, note: []byte("a line\n"), video: []byte("\x00\x00\x00\x18ftypmp42")} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return picture, note, video
}

var standIn = regexp.MustCompile(`lazygit-upload/[0-9a-f]{16}(\.[a-z0-9]+)?`)

func TestDroppedAndPastedFilesGoUpWithTheComment(t *testing.T) {
	picture, note, video := draftFixtures(t)
	add := map[string]func(*testing.T, *harness){
		"drop": func(t *testing.T, h *harness) {
			at := draftBoxAt(t, h, "Add comment")
			if !h.tester.DragFiles(at) {
				t.Fatal("the box does not take the files dragged over it")
			}
			if !h.tester.DropFiles(at, picture, note, video) {
				t.Fatal("the box did not take the drop")
			}
		},
		"paste": func(t *testing.T, h *harness) {
			copied, err := transfer.FileData(picture, note, video)
			if err != nil {
				t.Fatal(err)
			}
			h.tester.SetClipboardData(copied)
			h.tester.Key(ui.Cmd, ui.KeyV)
		},
	}
	for _, source := range []bool{false, true} {
		for way, act := range add {
			tab := "rich text"
			if source {
				tab = "markdown"
			}
			t.Run(way+" in "+tab, func(t *testing.T) {
				h, session := draftFilesHarness(t, source, repository.UploadsFiles)
				act(t, h)
				h.pollFor(t, "the files in the draft", func() bool { return len(standIn.FindAllString(h.app.issues.comment, -1)) == 3 })
				draft := h.app.issues.comment
				for _, want := range []string{"![截图 1](lazygit-upload/", `[日志 \[a\].log](lazygit-upload/`, "[clip.mp4](lazygit-upload/"} {
					if !strings.Contains(draft, want) {
						t.Errorf("the draft has no %q: %q", want, draft)
					}
				}
				if len(session.uploads) != 0 {
					t.Fatalf("uploaded before posting: %v", session.uploads)
				}
				if h.app.workspaceTab != sectionIssues {
					t.Fatalf("the drop was also opened as a file, on page %d", h.app.workspaceTab)
				}
				issueShot(t, h, "draft-files-"+way+"-"+strings.ReplaceAll(tab, " ", "-"))
				h.app.postIssueComment()
				h.waitFor(t, "the comment", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
				posted := session.written()
				if len(posted) != 1 || strings.Contains(posted[0], draftFilePrefix) || strings.Count(posted[0], "user-attachments/assets/abc") != 3 {
					t.Fatalf("posted %q", posted)
				}
				if len(session.uploads) != 3 || session.uploads[0] != filepath.Base(picture) {
					t.Fatalf("uploads = %q", session.uploads)
				}
				// The video stands alone in its line, so the page plays it.
				if !strings.Contains(posted[0], "\n\nhttps://github.com/user-attachments/assets/abc") {
					t.Errorf("the video is a link only: %q", posted[0])
				}
			})
		}
	}
}

func TestAFileTheServerDoesNotTakeSaysWhyAndTheOthersStay(t *testing.T) {
	picture, note, _ := draftFixtures(t)
	program, folder := filepath.Join(t.TempDir(), "setup.exe"), t.TempDir()
	if err := os.WriteFile(program, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []bool{false, true} {
		h, session := draftFilesHarness(t, source, repository.UploadsFiles)
		session.refuse = func(name string, size int64) error {
			if filepath.Ext(name) == ".exe" {
				return repository.UploadType
			}
			return nil
		}
		if !h.tester.DropFiles(draftBoxAt(t, h, "Add comment"), picture, program, folder, note) {
			t.Fatal("the box did not take the drop")
		}
		h.pollFor(t, "the accepted files", func() bool { return len(standIn.FindAllString(h.app.issues.comment, -1)) == 2 })
		h.refresh()
		for _, want := range []string{"setup.exe: " + string(repository.UploadType), filepath.Base(folder) + ": " + string(repository.UploadNotAFile)} {
			if !strings.Contains(strings.Join(h.texts(), "\n"), want) {
				t.Errorf("source %v: nothing says %q: %q", source, want, h.texts())
			}
		}
		if strings.Contains(h.app.issues.comment, "setup.exe") {
			t.Errorf("the refused file is in the draft: %q", h.app.issues.comment)
		}
	}
}

func TestAServerWithoutUploadsSaysSo(t *testing.T) {
	picture, note, _ := draftFixtures(t)
	pasted, err := os.ReadFile(picture)
	if err != nil {
		t.Fatal(err)
	}
	for name, refusal := range map[string]repository.UploadRefusal{
		"Gerrit": repository.UploadGerrit, "Bitbucket Cloud": repository.UploadBitbucketCloud, "no token": repository.UploadNoToken,
	} {
		for _, source := range []bool{false, true} {
			h, session := draftFilesHarness(t, source, repository.UploadsNothing)
			session.refuse = func(string, int64) error { return refusal }
			for way, act := range map[string]func(){
				"drop": func() {
					if !h.tester.DropFiles(draftBoxAt(t, h, "Add comment"), picture, note) {
						t.Errorf("%s, source %v: the box let the files through to the window", name, source)
					}
				},
				"paste": func() {
					h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pasted))))
					h.tester.Key(ui.Cmd, ui.KeyV)
				},
			} {
				dismissToasts(t, h)
				if err := h.tester.Click("Add comment"); err != nil {
					t.Fatal(err)
				}
				act()
				h.pollFor(t, name+": the reason after a "+way, func() bool {
					return strings.Contains(strings.Join(h.texts(), "\n"), string(refusal))
				})
			}
			if h.app.issues.comment != "" || h.app.workspaceTab != sectionIssues {
				t.Errorf("%s, source %v: draft %q on page %d", name, source, h.app.issues.comment, h.app.workspaceTab)
			}
			if h.tester.HasText("Paste or drop images and files") {
				t.Errorf("%s: the box asks for files", name)
			}
		}
	}
}

func TestALargeFileIsReadWhenItIsPosted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.zip")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), draftFileHeld+1), 0o600); err != nil {
		t.Fatal(err)
	}
	h, session := draftFilesHarness(t, false, repository.UploadsFiles)
	h.app.issues.comment = "See the trace"
	h.refresh()
	if !h.tester.DropFiles(draftBoxAt(t, h, "Add comment"), path) {
		t.Fatal("the box did not take the drop")
	}
	h.pollFor(t, "the file", func() bool { return standIn.MatchString(h.app.issues.comment) })
	file, ok := h.app.draftFiles.get(standIn.FindString(h.app.issues.comment))
	if !ok || file.data != nil || file.path != path {
		t.Fatalf("held %d bytes of %q", len(file.data), file.path)
	}
	draft := h.app.issues.comment

	// Gone from the disk, nothing is posted and the text stays.
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	h.app.postIssueComment()
	h.waitFor(t, "the failure", func() bool { return h.app.issues.busy == "" })
	h.refresh()
	want := "trace.zip was not uploaded, so nothing was posted. " + string(repository.UploadGone)
	if h.app.issues.comment != draft || len(session.written()) != 0 || h.app.issues.writeErr != want {
		t.Fatalf("draft %q, wrote %q, said %q", h.app.issues.comment, session.written(), h.app.issues.writeErr)
	}

	if err := os.Rename(path+".away", path); err != nil {
		t.Fatal(err)
	}
	h.app.postIssueComment()
	h.waitFor(t, "the comment", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
	if len(session.uploads) != 1 || len(session.written()) != 1 {
		t.Fatalf("uploads %q, wrote %q", session.uploads, session.written())
	}
	if _, held := h.app.draftFiles.get(standIn.FindString(draft)); held {
		t.Error("the posted file is still held")
	}
}

// A picture the app cannot draw, as a photo of a phone is, goes as a file.
func TestAPictureThatCannotBeDrawnGoesAsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.heic")
	if err := os.WriteFile(path, []byte("\x00\x00\x00\x18ftypheic"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []bool{false, true} {
		h, _ := draftFilesHarness(t, source, repository.UploadsFiles)
		if !h.tester.DropFiles(draftBoxAt(t, h, "Add comment"), path) {
			t.Fatal("the box did not take the drop")
		}
		h.pollFor(t, "the file", func() bool { return strings.Contains(h.app.issues.comment, "[photo.heic](lazygit-upload/") })
		if strings.Contains(h.app.issues.comment, "![") {
			t.Errorf("source %v: draft = %q", source, h.app.issues.comment)
		}
	}
}

// The dialogs' boxes take files too, over the page behind them.
func TestTheNewIssueFormTakesFiles(t *testing.T) {
	picture, note, _ := draftFixtures(t)
	h, issues := openIssuesHarness(t)
	session := &uploadingSession{issueSession: issues, kinds: repository.UploadsFiles}
	h.app.session = session
	h.app.openNewIssue()
	h.app.issues.newTitle = "With files"
	h.refresh()
	at := draftBoxAt(t, h, "Description")
	at.X, at.Y = at.X+80, at.Y+140 // from the heading down into the box
	if !h.tester.DropFiles(at, picture, note) {
		t.Fatalf("the form did not take the drop: %q", h.texts())
	}
	h.pollFor(t, "the files", func() bool { return len(standIn.FindAllString(h.app.issues.newBody, -1)) == 2 })
	issueShot(t, h, "issue-form-files")
	h.app.submitNewIssue()
	h.waitFor(t, "the issue", func() bool { return !h.app.issues.submitting })
	posted := strings.Join(session.written(), "\n")
	if strings.Contains(posted, draftFilePrefix) || strings.Count(posted, "user-attachments/assets/abc") != 2 {
		t.Fatalf("posted %q", posted)
	}
}

func TestPostingGivesTheTextBackWhenTheServerRefuses(t *testing.T) {
	_, note, _ := draftFixtures(t)
	h, session := draftFilesHarness(t, false, repository.UploadsFiles)
	files := h.app.addToDraft(context.Background(), session, filesAt([]string{note}))
	if len(files) != 1 {
		t.Fatalf("added %+v", files)
	}
	text := "see " + files[0].markdown()
	body := text
	err := h.app.draftFiles.post(context.Background(), session, func(context.Context) error {
		if strings.Contains(body, draftFilePrefix) {
			t.Errorf("sent %q", body)
		}
		return repository.UploadType
	}, &body)
	if err == nil || body != text {
		t.Fatalf("%v, text %q", err, body)
	}
	if _, held := h.app.draftFiles.get(files[0].url); !held {
		t.Error("the file of a refused comment is gone")
	}
}
