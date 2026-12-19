package app

import (
	"image/color"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

const testBinaryImagePatch = "diff --git a/picture.png b/picture.png\n" +
	"index 1111111..2222222 100644\n" +
	"Binary files a/picture.png and b/picture.png differ\n"

func TestMediaReviewExplainsAbsentAndLocalLFSSides(t *testing.T) {
	oldPreview := decodeMediaPreview(repository.MediaBlob{})
	if oldPreview.present {
		t.Fatal("an absent addition side became an empty image")
	}
	newPreview := decodeMediaPreview(repository.MediaBlob{Present: true, Unavailable: "Git LFS object is not available locally"})
	if newPreview.unavailable == "" || newPreview.bitmap != nil {
		t.Fatalf("missing LFS preview = %#v", newPreview)
	}
	media := &mediaReview{old: oldPreview, new: newPreview}
	tester := ui.NewTester(func() {
		mediaReviewView(media, "added.png")
	}, 900, 500)
	t.Cleanup(tester.Close)
	tester.Frame()
	for _, want := range []string{"No file on this side", "Preview unavailable", "Git LFS object is not available locally"} {
		if !tester.HasText(want) {
			t.Errorf("missing/LFS explanation has no %q", want)
		}
	}
}

func TestSameMediaReviewComparesContentNotDecodedBitmapIdentity(t *testing.T) {
	data := testPNG(t, 2, 3, color.RGBA{R: 255, A: 255})
	first := &mediaReview{old: decodeMediaData(data), new: decodeMediaPreview(repository.MediaBlob{})}
	second := &mediaReview{old: decodeMediaData(append([]byte(nil), data...)), new: decodeMediaPreview(repository.MediaBlob{})}
	if !sameMediaReview(first, second) {
		t.Fatal("identical encoded images decoded into different bitmaps compared as changed")
	}
	second.old = decodeMediaData(testPNG(t, 2, 3, color.RGBA{B: 255, A: 255}))
	if sameMediaReview(first, second) {
		t.Fatal("different image content compared as unchanged")
	}
	if !sameMediaReview(nil, nil) || sameMediaReview(first, nil) {
		t.Fatal("nil media reviews did not compare correctly")
	}
}

func TestLargeMediaPreviewKeepsOnlyDisplaySizedPixels(t *testing.T) {
	preview := decodeMediaData(testPNG(t, 3000, 1200, color.RGBA{R: 255, A: 255}))
	if preview.problem != "" || preview.bitmap == nil {
		t.Fatalf("valid large image was not decoded: %q", preview.problem)
	}
	if width, height := preview.bitmap.Size(); width != 2560 || height != 1024 {
		t.Fatalf("decoded pixels = %d × %d, want the bounded 2560 × 1024 preview", width, height)
	}
	if preview.width != 3000 || preview.height != 1200 {
		t.Fatalf("original dimensions changed: %d × %d", preview.width, preview.height)
	}
}

func TestMediaDecodeRejectsInvalidAndOversizedImages(t *testing.T) {
	invalid := decodeMediaPreview(repository.MediaBlob{Present: true, Data: []byte("not an image")})
	if invalid.problem == "" || invalid.bitmap != nil {
		t.Fatalf("invalid media preview = %#v", invalid)
	}
	// The encoded-size bound is enforced before this decoder by repository.Media.
	// Keep the decoder's independent pixel bound covered without allocating a
	// hostile image by declaring enormous dimensions in an otherwise tiny GIF.
	gifHeader := []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00")
	oversized := decodeMediaPreview(repository.MediaBlob{Present: true, Data: gifHeader})
	if oversized.problem == "" {
		t.Fatal("oversized image reached the bitmap decoder")
	}
}
