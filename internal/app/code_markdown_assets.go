package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"net/http"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// The helpers below follow mygo's examples/markdown-editor: images a document
// names are loaded off the UI thread and painted into their attachments, files
// dropped on the preview are copied beside the document, and local links are
// shown in their folder rather than opened.

const (
	maxMarkdownImage = 20 << 20
	maxCopiedFile    = 100 << 20

	// A 640-DIP inline image can show at 2× without retaining the original
	// bitmap. MyGo decodes large PNGs directly into this smaller buffer.
	maxMarkdownPreviewSide = 1280
)

type markdownLoadState uint8

const (
	markdownImageLoading markdownLoadState = iota + 1
	markdownImageLoaded
	markdownImageFailed
)

type markdownImageKey struct{ base, url string }

type markdownPicture struct {
	source        ui.ImageSource
	width, height float32 // image dimensions before downsampling
}

// markdownPlaceholderSize remembers an attachment's size before its
// placeholder gave it one, so the picture can take the size the document asked.
type markdownPlaceholderSize struct {
	w, h   float32
	failed bool // the picture could not be loaded: the box says so
}

// markdownImages caches loaded pictures for this tab. Workers fetch and decode
// them, then publish to the cache on the UI thread.
type markdownImages struct {
	images   map[markdownImageKey]markdownPicture
	state    map[markdownImageKey]markdownLoadState
	revision *ui.Signal[int]
}

func newMarkdownImages() *markdownImages {
	return &markdownImages{
		images:   map[markdownImageKey]markdownPicture{},
		state:    map[markdownImageKey]markdownLoadState{},
		revision: ui.NewSignal(0),
	}
}

// pump requests new pictures and applies results and placeholders to this document.
func (s *markdownImages) pump(services uiServices, doc *mdeditor.Document, base string) {
	text := doc.Text()
	changed := false
	for _, run := range text.Runs(0, text.Len()) {
		at := run.Attributes.Attachment
		if at == nil || at.Image != nil || at.Kind != richtext.ImageObject {
			continue
		}
		key := markdownImageKey{base, at.URL}
		s.request(services, key)
		placeholder, _ := at.Data.(markdownPlaceholderSize)
		changed = changed || at.Draw == nil || s.state[key] == markdownImageLoaded ||
			s.state[key] == markdownImageFailed && !placeholder.failed
	}
	if changed {
		s.paint(doc, base)
	}
}

func (s *markdownImages) request(services uiServices, key markdownImageKey) {
	if key.url == "" || s.state[key] != 0 {
		return
	}
	s.state[key] = markdownImageLoading
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportBackgroundPanic(recovered)
				func() {
					defer func() { _ = recover() }()
					services.Post(func() {
						s.state[key] = markdownImageFailed
						s.revision.Set(s.revision.Peek() + 1)
					})
				}()
			}
		}()
		data, err := fetchMarkdownImage(key.base, key.url)
		var picture markdownPicture
		if err == nil {
			picture, err = decodeMarkdownPicture(data)
		}
		services.Post(func() {
			if err != nil {
				s.state[key] = markdownImageFailed
			} else {
				s.images[key], s.state[key] = picture, markdownImageLoaded
			}
			s.revision.Set(s.revision.Peek() + 1)
		})
	}()
}

func decodeMarkdownPicture(data []byte) (markdownPicture, error) {
	bitmap, err := ui.DecodeBitmapScaled(data, maxMarkdownPreviewSide)
	if err != nil {
		// As in ui.DecodeImage, keep vector images at their intrinsic size.
		if svg, svgErr := ui.ParseSVG(data); svgErr == nil {
			w, h := svg.Size()
			if w > 0 && h > 0 {
				return markdownPicture{svg, w, h}, nil
			}
		}
		return markdownPicture{}, err
	}

	w, h := bitmap.Size()
	if max(w, h) < maxMarkdownPreviewSide {
		return markdownPicture{bitmap, float32(w), float32(h)}, nil
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	// GIF metadata describes the animation's canvas. MyGo shows its first
	// frame, which can have different dimensions from the canvas.
	if err != nil || format == "gif" || max(config.Width, config.Height) <= maxMarkdownPreviewSide {
		return markdownPicture{bitmap, float32(w), float32(h)}, nil
	}
	// MyGo applies EXIF orientation before scaling. Restore the original
	// layout dimensions in the orientation of the decoded bitmap.
	if (w > h) != (config.Width > config.Height) {
		config.Width, config.Height = config.Height, config.Width
	}
	return markdownPicture{bitmap, float32(config.Width), float32(config.Height)}, nil
}

// paint gives every picture-less attachment its picture or a placeholder,
// keeping the caret and the viewport the source sync established.
func (s *markdownImages) paint(doc *mdeditor.Document, base string) {
	anchor, caret := doc.Selection()
	doc.Rich().Edit(func(e *richtext.Edit) {
		for i, run := range e.Text().Runs(0, e.Text().Len()) {
			at := run.Attributes.Attachment
			if at == nil || at.Image != nil || at.Kind != richtext.ImageObject {
				continue
			}
			cloned := *at
			switch picture := s.images[markdownImageKey{base, at.URL}]; {
			case picture.source != nil:
				cloned.Image, cloned.Draw = picture.source, nil
				if size, ok := at.Data.(markdownPlaceholderSize); ok {
					cloned.Width, cloned.Height, cloned.Data = size.w, size.h, nil
				}
				if cloned.Width <= 0 && cloned.Height <= 0 {
					// Keep the layout of an image with no explicit dimensions.
					// Sized and Zoom still control Markdown serialization.
					w, h := ui.ImageSize(picture.source)
					if w != picture.width || h != picture.height {
						w, h = picture.width, picture.height
						if cloned.Zoom > 0 {
							w, h = w*cloned.Zoom, h*cloned.Zoom
						}
						cloned.Width, cloned.Height = w, h
					}
				}
			case at.Draw != nil:
				size, _ := at.Data.(markdownPlaceholderSize)
				if s.state[markdownImageKey{base, at.URL}] != markdownImageFailed || size.failed {
					continue
				}
				markdownPlaceholder(&cloned, true)
			default:
				markdownPlaceholder(&cloned, s.state[markdownImageKey{base, at.URL}] == markdownImageFailed)
			}
			attrs := run.Attributes
			attrs.Attachment = &cloned
			e.ReplaceString(i, i+1, string(richtext.ObjectReplacement), attrs)
		}
	})
	if a, c := doc.Selection(); a != anchor || c != caret {
		doc.SetSelection(anchor, caret)
	}
}

// markdownPlaceholder draws an image that is not loaded, or cannot be, as a
// labeled box of the size the document gives it.
func markdownPlaceholder(at *richtext.Attachment, failed bool) {
	label := at.Name
	if label == "" {
		label = path.Base(at.URL)
	}
	// A box made before keeps the size the document asked for.
	size, ok := at.Data.(markdownPlaceholderSize)
	if !ok {
		size = markdownPlaceholderSize{w: at.Width, h: at.Height}
	}
	at.Width, at.Height = size.w, size.h
	size.failed = failed
	at.Data = size
	badge := strings.Contains(at.URL, "img.shields.io")
	switch {
	case at.Width > 0 && at.Height > 0:
	case badge:
		at.Width, at.Height = float32(16+7*len([]rune(label))), 20
	case at.Sized:
	case at.Width > 0:
		at.Height = at.Width
	default:
		at.Width, at.Height = 640, 360
	}
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		radius := min(r.H/2, 8)
		p.Clip(r, radius, func() {
			fill := style.Hex("#30363d")
			if failed && !badge {
				fill = style.Hex("#3d2b2e")
			}
			p.Fill(r, fill, radius)
			size := float32(14)
			if badge {
				size = 11
			}
			text := p.ShapeText(label, style.Of(style.FontSize(size), style.FontWeight(600)), max(r.W-16, 1))
			tw, th := text.Width, text.Height
			top := r.Y + (r.H-th)/2
			if failed && !badge && r.H >= 56 {
				// Says why the box is empty, under the name.
				note := p.ShapeText(tr("Image not found or unreadable"), style.FontSize(12), max(r.W-16, 1))
				nw, nh := note.Width, note.Height
				top = r.Y + (r.H-th-nh-4)/2
				p.Text(note, r.X+(r.W-nw)/2, top+th+4, style.Hex("#ffb4a9"))
			}
			p.Text(text, r.X+(r.W-tw)/2, top, style.RGB(255, 255, 255))
		})
	}
}

// fetchMarkdownImage reads an image from the web or from a file, relative to
// base, the document's folder, unless absolute.
func fetchMarkdownImage(base, url string) ([]byte, error) {
	var body io.ReadCloser
	switch {
	case strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://"):
		client := http.Client{Timeout: 15 * time.Second}
		response, err := client.Get(url)
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return nil, errors.New(response.Status)
		}
		body = response.Body
	case strings.Contains(url, "://") || strings.HasPrefix(url, "#"):
		return nil, errors.New("unsupported address")
	default:
		name, err := markdownLocalPath(base, url)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		body = file
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxMarkdownImage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMarkdownImage {
		return nil, errors.New("image is larger than 20 MB")
	}
	return data, nil
}

// markdownLocalPath returns the ordinary file a link names, relative to base
// unless absolute. A path on another machine is refused: opening one would
// sign in to whatever the document names.
func markdownLocalPath(base, link string) (string, error) {
	name := strings.SplitN(strings.SplitN(link, "#", 2)[0], "?", 2)[0]
	if unescaped, err := neturl.PathUnescape(name); err == nil {
		name = unescaped
	}
	if name == "" || strings.HasPrefix(name, `\\`) || strings.HasPrefix(name, "//") {
		return "", errors.New("not a local file")
	}
	name = filepath.FromSlash(name)
	if !filepath.IsAbs(name) {
		if base == "" {
			return "", errors.New("the document has no folder")
		}
		name = filepath.Join(base, name)
	}
	info, err := os.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a file")
	}
	return name, nil
}

// markdownStored is told, once files are in dir, how many were copied there
// and how many it already held with the same content. It is not called for
// files left where they are. It runs off the UI thread.
type markdownStored func(copied, reused int, dir string)

// markdownStoreImages copies dropped or pasted images into a folder of the
// document's. It never overwrites: identical content is reused, other content
// gets a number. One failure adds nothing.
func markdownStoreImages(base string, stored markdownStored) mdeditor.ImageStore {
	return func(ctx context.Context, files []mdeditor.ImageFile, folder string) (images []mdeditor.Image, err error) {
		dir, err := markdownMakeFolder(base, folder)
		if err != nil {
			return nil, err
		}
		var created []string
		defer func() {
			if err != nil {
				for _, p := range created {
					os.Remove(p)
				}
			}
		}()
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			image, made, err := markdownStoreImage(base, dir, file)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file.Name, err)
			}
			if made != "" {
				created = append(created, made)
			}
			images = append(images, image)
		}
		if dir != "" && stored != nil {
			stored(len(created), len(images)-len(created), dir)
		}
		return images, nil
	}
}

// markdownStoreFiles links to dropped files where they are, or to copies of
// them in a folder of the document's.
func markdownStoreFiles(base string, stored markdownStored) mdeditor.FileStore {
	return func(ctx context.Context, paths []string, folder string) (links []mdeditor.File, err error) {
		dir, err := markdownMakeFolder(base, folder)
		if err != nil {
			return nil, err
		}
		var created []string
		defer func() {
			if err != nil {
				for _, p := range created {
					os.Remove(p)
				}
			}
		}()
		for _, p := range paths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			name, at := filepath.Base(p), p
			info, err := os.Stat(p)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if dir != "" {
				if info.IsDir() {
					return nil, fmt.Errorf("%s: a folder can't be added, drop the files in it", name)
				}
				if !info.Mode().IsRegular() {
					return nil, fmt.Errorf("%s: not a regular file", name)
				}
				if info.Size() > maxCopiedFile {
					return nil, fmt.Errorf("%s: larger than 100 MB", name)
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				name = markdownSafeFileName(name)
				var made bool
				if at, made, err = markdownPlace(dir, name, data); err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				if made {
					created = append(created, at)
				}
				name = filepath.Base(at)
			}
			links = append(links, mdeditor.File{Name: name, URL: markdownLink(base, at)})
		}
		if dir != "" && stored != nil {
			stored(len(created), len(links)-len(created), dir)
		}
		return links, nil
	}
}

func markdownMakeFolder(base, folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	if strings.ContainsRune(folder, 0) {
		return "", errors.New("the folder name is not valid")
	}
	dir := folder
	if !filepath.IsAbs(dir) {
		if base == "" {
			return "", errors.New("this document has no folder, give an absolute folder")
		}
		dir = filepath.Join(base, dir)
	}
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return "", fmt.Errorf("%s is a file, not a folder", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create the folder %s: %w", dir, err)
	}
	return dir, nil
}

func markdownStoreImage(base, dir string, file mdeditor.ImageFile) (image mdeditor.Image, created string, err error) {
	data := file.Data
	if data == nil {
		info, err := os.Stat(file.Path)
		if err != nil {
			return image, "", err
		}
		if info.IsDir() {
			return image, "", errors.New("a folder can't be added, drop the files in it")
		}
		if !info.Mode().IsRegular() {
			return image, "", errors.New("not a regular file")
		}
		if info.Size() > maxMarkdownImage {
			return image, "", errors.New("larger than 20 MB")
		}
		if data, err = os.ReadFile(file.Path); err != nil {
			return image, "", err
		}
	}
	picture, err := decodeMarkdownPicture(data)
	if err != nil {
		return image, "", errors.New("isn't a picture the editor can open (PNG, JPEG, GIF, WebP, BMP, TIFF)")
	}
	name, p := file.Name, file.Path
	if dir != "" {
		name = markdownSafeFileName(file.Name)
		var made bool
		if p, made, err = markdownPlace(dir, name, data); err != nil {
			return image, "", err
		}
		if made {
			created = p
		}
	}
	w, h := picture.width, picture.height
	if w > 640 {
		h, w = h*640/w, 640
	}
	return mdeditor.Image{Name: strings.TrimSuffix(name, filepath.Ext(name)), URL: markdownLink(base, p), Source: picture.source, Width: w, Height: h}, created, nil
}

// markdownPlace writes data to dir under name, or the first numbered variant
// that does not hold other content, and reports whether it made a file.
func markdownPlace(dir, name string, data []byte) (string, bool, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	sum := sha256.Sum256(data)
	for n := 0; n < 1000; n++ {
		candidate := name
		if n > 0 {
			candidate = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		target := filepath.Join(dir, candidate)
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, werr := file.Write(data)
			if err := errors.Join(werr, file.Close()); err != nil {
				os.Remove(target)
				return "", false, err
			}
			return target, true, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", false, err
		}
		if existing, rerr := os.ReadFile(target); rerr == nil && sha256.Sum256(existing) == sum && bytes.Equal(existing, data) {
			return target, false, nil
		}
	}
	return "", false, errors.New("too many files with that name")
}

// markdownSafeFileName keeps what every file system accepts.
func markdownSafeFileName(name string) string {
	ext := filepath.Ext(name)
	if len(ext) < 2 || strings.Trim(ext[1:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		ext = ""
	}
	var b strings.Builder
	for _, r := range strings.TrimSuffix(name, ext) {
		switch {
		case r < 0x20, r == 0x7f, strings.ContainsRune(`\/:*?"<>|`, r):
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	stem := strings.Trim(b.String(), ". ")
	if stem == "" {
		stem = "image"
	}
	return stem + strings.ToLower(ext)
}

// markdownLink names a file as the document does: relative to its folder when
// under it, with every segment escaped so a space cannot end the link.
func markdownLink(base, p string) string {
	if base != "" {
		if rel, err := filepath.Rel(base, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			p = rel
		}
	}
	parts := strings.Split(filepath.ToSlash(p), "/")
	for i, part := range parts {
		parts[i] = neturl.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// openMarkdownLocalLink opens the file a link names as a tab of the code view,
// where a Markdown file comes up in the same editor the user chose, instead of
// leaving the app. The link is the document's: relative to its folder, or to
// the repository's root, which is how READMEs usually name files. A file
// outside the workspace is shown in its folder, never run: a document must not
// be able to start a program.
func (a *app) openMarkdownLocalLink(base string) func(string) {
	return func(link string) {
		if u, err := neturl.Parse(link); err == nil && len(u.Scheme) > 1 {
			return
		}
		target, err := markdownLocalPath(base, link)
		if err != nil && a.snapshot.Root != "" && !filepath.IsAbs(link) {
			if root, rootErr := markdownLocalPath(a.snapshot.Root, link); rootErr == nil {
				target, err = root, nil
			}
		}
		if err != nil {
			a.notify("error", "Could not show the file", safeError(err))
			return
		}
		if root := a.snapshot.Root; root != "" {
			if rel, relErr := filepath.Rel(root, target); relErr == nil && rel != "." &&
				rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				a.openPinnedCodeFile(filepath.ToSlash(rel), 0)
				return
			}
		}
		go func() {
			defer a.recoverBackground()
			mygo.Shell.ShowItemInFolder(target)
		}()
	}
}

// downloadMarkdownImage has the user save a copy of an image of the document.
func (a *app) downloadMarkdownImage(base string) func(mdeditor.Image) {
	return func(img mdeditor.Image) {
		go func() {
			defer a.recoverBackground()
			err := saveMarkdownImageCopy(base, img)
			if err != nil {
				a.update(func() { a.notify("error", "Could not save the image", safeError(err)) })
			}
		}()
	}
}

func saveMarkdownImageCopy(base string, img mdeditor.Image) error {
	if img.URL == "" {
		return errors.New("this image has no file to save")
	}
	data, err := fetchMarkdownImage(base, img.URL)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "lazygitgo-image-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	name := markdownDownloadName(img, data)
	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	_, err = mygo.Dialog.SaveCopy(target, name)
	return err
}

func markdownDownloadName(img mdeditor.Image, data []byte) string {
	if u, err := neturl.Parse(img.URL); err == nil {
		if name := markdownSafeFileName(filepath.Base(u.Path)); u.Path != "" && filepath.Ext(name) != "" {
			return name
		}
	}
	name := img.Name
	if name == "" {
		name = "image"
	}
	ext := ".png"
	switch kind := http.DetectContentType(data); {
	case kind == "image/jpeg":
		ext = ".jpg"
	case kind == "image/gif":
		ext = ".gif"
	case kind == "image/webp":
		ext = ".webp"
	case bytes.Contains(data[:min(len(data), 512)], []byte("<svg")):
		ext = ".svg"
	}
	return markdownSafeFileName(strings.TrimSuffix(name, filepath.Ext(name)) + ext)
}
