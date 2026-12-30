package app

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	// markdownThumbWidth is the widest a picture is shown for it to be decoded
	// at the size it is shown, as the avatars of a README's sponsors are:
	// a hundred of them, 60 wide of 460, take 6 MB and not 70.
	markdownThumbWidth = 128
	// markdownThumbSide is the least such a picture is decoded to, and
	// markdownThumbScale how many pixels it has for each it is shown on, for
	// displays that scale and the preview's zoom.
	markdownThumbSide  = 128
	markdownThumbScale = 2
)

// markdownImageWidths gives the width a document shows each of its small
// pictures at, by address. One it shows wider somewhere, or without a width
// in pixels, is not in it.
type markdownImageWidths map[string]int

var (
	markdownImgTag  = regexp.MustCompile(`(?is)<img\s[^>]*>`)
	markdownImgAttr = regexp.MustCompile(`(?is)[\s"'](src|width|style)\s*=\s*("[^"]*"|'[^']*'|[^\s"'>]+)`)
)

func readMarkdownImageWidths(text string) markdownImageWidths {
	widths := markdownImageWidths{}
	for _, tag := range markdownImgTag.FindAllString(text, -1) {
		src, width := "", 0
		styled := false
		for _, attr := range markdownImgAttr.FindAllStringSubmatch(tag, -1) {
			value := strings.TrimSpace(html.UnescapeString(strings.Trim(attr[2], `"'`)))
			switch strings.ToLower(attr[1]) {
			case "src":
				src = value
			case "width":
				width, _ = strconv.Atoi(strings.TrimSuffix(strings.ToLower(value), "px"))
			case "style":
				styled = true
			}
		}
		if src == "" {
			continue
		}
		if width <= 0 || width > markdownThumbWidth || styled {
			width = markdownThumbWidth + 1
		}
		widths[src] = max(widths[src], width)
	}
	if len(widths) == 0 {
		return nil
	}
	// A picture that Markdown shows too, or a <picture>, has no width there.
	rest := html.UnescapeString(markdownImgTag.ReplaceAllString(text, " "))
	for src, width := range widths {
		if width > markdownThumbWidth || strings.Contains(rest, src) {
			delete(widths, src)
		}
	}
	return widths
}

// setImageWidths has the pictures read from now on decoded for text. They are
// looked for when the first is read, off the UI thread.
func (m *codeMarkdownEditor) setImageWidths(text string) {
	read := sync.OnceValue(func() markdownImageWidths { return readMarkdownImageWidths(text) })
	m.imageWidths.Store(&read)
}

// textImageWidth is imageWidth for the pictures of the preview's text. While
// it is edited in they are whole, for one can be dragged to any size.
func (m *codeMarkdownEditor) textImageWidth(url string) int {
	if m.wholeImages || m.edited {
		return 0
	}
	width := m.imageWidth(url)
	m.thumbs = m.thumbs || width > 0
	return width
}

// loadingWidth is imageWidth for a picture about to be read for the document's
// own HTML, which outgrown then knows of. It is safe from any goroutine.
func (m *codeMarkdownEditor) loadingWidth(url string) int {
	width := m.imageWidth(url)
	m.loadedMu.Lock()
	defer m.loadedMu.Unlock()
	if width == 0 {
		delete(m.loaded, url)
		return 0
	}
	if m.loaded == nil {
		m.loaded = map[string]int{}
	}
	m.loaded[url] = width
	return width
}

// outgrown reports, once, that a picture of the document's HTML is now shown
// larger than it was decoded for.
func (m *codeMarkdownEditor) outgrown() bool {
	m.loadedMu.Lock()
	defer m.loadedMu.Unlock()
	for url, had := range m.loaded {
		if width := m.imageWidth(url); width == 0 || width > had {
			clear(m.loaded)
			return true
		}
	}
	return false
}

// imageWidth is the width the document shows the picture at, or 0 for one to
// be decoded whole. It is safe from any goroutine.
func (m *codeMarkdownEditor) imageWidth(url string) int {
	if read := m.imageWidths.Load(); read != nil {
		return (*read)()[url]
	}
	return 0
}

// wholeMarkdownPicture has every picture decoded as it is.
func wholeMarkdownPicture(string) int { return 0 }

// markdownDecodedSide is the longest side a picture of w by h pixels, shown
// width wide, is decoded to.
func markdownDecodedSide(w, h, width int) int {
	if width <= 0 || w <= 0 || h <= 0 {
		return maxMarkdownPreviewSide
	}
	side := max(markdownThumbSide, width*markdownThumbScale)
	if h > w { // width is of the shorter side
		side = int(min(int64(side)*int64(h)/int64(w), maxMarkdownPreviewSide))
	}
	return min(side, maxMarkdownPreviewSide)
}
