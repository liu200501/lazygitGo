package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxMediaReviewPixels int64 = 40_000_000

// A before/after view does not need forty million retained pixels per side.
// This bounds an RGBA preview to 25 MiB before renderer mipmaps while keeping
// enough detail for a large screen. Decoding the source is still bounded above
// by maxMediaReviewPixels.
const maxMediaPreviewSide = 2560

type mediaPreview struct {
	present     bool
	unavailable string
	problem     string
	bitmap      *ui.Bitmap
	width       int
	height      int
	// digest lets quiet reloads compare pictures without retaining their
	// encoded bytes for the life of the preview.
	digest [sha256.Size]byte
}

type mediaReview struct {
	old mediaPreview
	new mediaPreview
}

func sameMediaReview(a, b *mediaReview) bool {
	if a == nil || b == nil {
		return a == b
	}
	return sameMediaPreview(a.old, b.old) && sameMediaPreview(a.new, b.new)
}

func sameMediaPreview(a, b mediaPreview) bool {
	return a.present == b.present && a.unavailable == b.unavailable && a.problem == b.problem &&
		a.width == b.width && a.height == b.height && a.digest == b.digest
}

func isMediaPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

// loadMediaReview is called from the same worker as its textual diff, so the
// caller's existing hash/token checks reject both stale text and stale images.
func loadMediaReview(ctx context.Context, session repository.Session, request repository.MediaRequest) (*mediaReview, error) {
	pair, err := requireChangesSession(session).Media(ctx, request)
	if err != nil {
		return nil, err
	}
	return &mediaReview{old: decodeMediaPreview(pair.Old), new: decodeMediaPreview(pair.New)}, nil
}

func decodeMediaPreview(blob repository.MediaBlob) mediaPreview {
	preview := mediaPreview{present: blob.Present, unavailable: blob.Unavailable}
	if !blob.Present || blob.Unavailable != "" {
		return preview
	}
	return decodeMediaData(blob.Data)
}

// decodeMediaData validates and decodes image bytes already read by an editor.
func decodeMediaData(data []byte) mediaPreview {
	preview := mediaPreview{present: true, digest: sha256.Sum256(data)}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		preview.problem = "This side is not a supported image"
		return preview
	}
	if int64(config.Width) > maxMediaReviewPixels/int64(config.Height) {
		preview.problem = "Image has more than 40 million pixels"
		return preview
	}
	preview.bitmap, err = ui.DecodeBitmapScaled(data, maxMediaPreviewSide)
	if err != nil {
		preview.problem = "This side is not a supported image"
		return preview
	}
	preview.width, preview.height = config.Width, config.Height
	return preview
}

// mediaReviewView shows both sides of a media file as they are now; remake it
// (DynamicOn the review) when the review changes.
func mediaReviewView(media *mediaReview, path string) {
	if media == nil {
		return
	}
	ui.Row().Style(s.Grow(1), s.Gap(12)).Children(func() {
		mediaSideView("Before", path, media.old)
		mediaSideView("After", path, media.new)
	})
}

func mediaSideView(label, path string, preview mediaPreview) {
	ui.Column().Style(mediaPaneStyle, s.Gap(6), s.Padding(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Grow(1))
			if preview.width > 0 {
				ui.Textf("%d × %d", preview.width, preview.height).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		})
		switch {
		case !preview.present:
			mediaMessage("No file on this side", "")
		case preview.unavailable != "":
			mediaMessage("Preview unavailable", preview.unavailable)
		case preview.problem != "" || preview.bitmap == nil:
			problem := preview.problem
			if problem == "" {
				problem = "This side could not be decoded"
			}
			mediaMessage("Preview unavailable", problem)
		default:
			ui.Image(preview.bitmap).Fit(ui.Contain).Role(ui.RoleImage).
				Label(trf("%s image: %s", tr(label), path)).Style(mediaPaneStyle)
		}
	})
}

func mediaMessage(title, detail string) {
	ui.Column().Style(mediaPaneStyle, s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
		ui.Text(tr(title)).Style(s.TextColor(s.Palette.TextMuted))
		if detail != "" {
			ui.Text(tr(detail)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.TextAlign(s.Center))
		}
	})
}

// binaryFileView shows a decodable image without offering an editor that
// could corrupt its bytes. Other binary formats keep the compact explanation.
func binaryFileView(path string, preview *mediaPreview, controls func()) {
	ui.Column().Style(mediaPaneStyle, s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(8)).Children(func() {
		if preview != nil && preview.bitmap != nil {
			ui.Image(preview.bitmap).Fit(ui.Contain).Role(ui.RoleImage).Label(path).Style(mediaPaneStyle)
			if preview.width > 0 {
				ui.Textf("%d × %d", preview.width, preview.height).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		}
		ui.Text(tr("This file is binary and cannot be edited here.")).
			Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		if controls != nil {
			controls()
		}
	})
}

// noTextualDiffOrMedia keeps the established fallback for unsupported binary
// files while allowing every image pane and fullscreen view to share previews.
func noTextualDiffOrMedia(media *mediaReview, path string) {
	if media != nil {
		mediaReviewView(media, path)
		return
	}
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(tr("No textual diff")).Style(s.TextColor(s.Palette.TextMuted))
	})
}

var mediaPaneStyle = s.Of(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill))
