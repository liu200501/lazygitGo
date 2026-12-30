package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

func TestMarkdownImageAppearsWithoutAppRedraw(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
			_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="red"/></svg>`)
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	a := newApp(fakeOpener{})
	markdown := "![preview](" + server.URL + "/preview.svg)"
	document := &codeDocument{path: "preview.md", state: newCodeEditorState("preview.md", []byte(markdown))}
	tt := ui.NewTester(func() {
		newUI()
		a.codeMarkdownPreview(document, 0)
	}, 960, 720)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	close(release)
	if document.markdown == nil {
		t.Fatal("the Markdown preview did not mount")
	}
	before := uiRevision().Peek()
	deadline := time.After(3 * time.Second)
	for {
		if tt.FrameRequested() {
			tt.Frame()
		}
		text := ui.Untrack(document.markdown.doc.Text)
		if attachment := text.AttributesAt(0).Attachment; attachment != nil && attachment.Image != nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("the decoded image did not appear without an app redraw")
		default:
			runtime.Gosched()
		}
	}
	if got := uiRevision().Peek(); got != before {
		t.Fatalf("publishing an image advanced the app revision from %d to %d", before, got)
	}
}

func TestMarkdownPreviewScalesPixelsAndKeepsOriginalFile(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1600, 800))); err != nil {
		t.Fatal(err)
	}
	picture, err := decodeMarkdownPicture(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if w, h := ui.ImageSize(picture.source); w != 1280 || h != 640 {
		t.Errorf("preview bitmap is %v × %v, want 1280 × 640", w, h)
	}
	if picture.width != 1600 || picture.height != 800 {
		t.Errorf("intrinsic image size is %v × %v, want 1600 × 800", picture.width, picture.height)
	}

	const markdown = "![wide](wide.png)"
	doc := mdeditor.NewDocument(markdown)
	images := newMarkdownImages()
	images.images[markdownImageKey{url: "wide.png"}] = picture
	images.paint(doc, "", wholeMarkdownPicture)
	attachment := doc.Text().AttributesAt(0).Attachment
	if attachment == nil || attachment.Image != picture.source || attachment.Width != 1600 || attachment.Height != 800 {
		t.Errorf("preview did not keep the original layout: %+v", attachment)
	}
	if got := strings.TrimSpace(doc.Markdown()); got != markdown {
		t.Errorf("preview rewrote Markdown to %q", got)
	}

	dir := t.TempDir()
	img, saved, err := markdownStoreImage(dir, dir, mdeditor.ImageFile{Name: "wide.png", Data: data.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := ui.ImageSize(img.Source); w != 1280 || h != 640 {
		t.Errorf("inserted bitmap is %v × %v, want 1280 × 640", w, h)
	}
	if img.Width != 640 || img.Height != 320 {
		t.Errorf("inserted image layout is %v × %v, want 640 × 320", img.Width, img.Height)
	}
	original, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, data.Bytes()) {
		t.Error("inserting the preview changed the original PNG")
	}
}

// What a drop that cannot be taken says is about the file: a folder is not a
// file to link, and a file that is no picture is not one to show.
func TestMarkdownStoreSaysWhyAFileWasNotTaken(t *testing.T) {
	base := t.TempDir()
	folder := filepath.Join(base, "folder")
	os.Mkdir(folder, 0o755)
	broken := filepath.Join(base, "broken.png")
	os.WriteFile(broken, []byte("nope"), 0o644)

	_, err := markdownStoreFiles(base, nil)(context.Background(), []string{folder}, "assets")
	if err == nil || !strings.Contains(err.Error(), "folder can't be added") {
		t.Errorf("a folder: %v", err)
	}
	_, err = markdownStoreImages(base, nil)(context.Background(), []mdeditor.ImageFile{{Name: "broken.png", Path: broken}}, "assets")
	if err == nil || !strings.Contains(err.Error(), "broken.png: isn't a picture") {
		t.Errorf("a file that is no picture: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "assets", "broken.png")); err == nil {
		t.Error("the broken file was copied in")
	}
}
